/*
 * Copyright 2024 hopeio. All rights reserved.
 * Licensed under the MIT License that can be found in the LICENSE file.
 * @Created by jyb
 */

package log

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"

	"go.uber.org/zap/buffer"
	"go.uber.org/zap/zapcore"
)

var consoleBufPool = buffer.NewPool()

// NewConsoleEncoder 返回控制台编码器：时间/级别/调用点/消息按 console 排版直接写进行缓冲，
// 字段与原生 console 编码器一样整条一次 JSON 编码（内嵌 JSON 编码器持有 With 上下文），
// 再单趟平铺成 k=v。字符串值不带引号（转义仍还原），嵌套对象/数组保持 JSON。
// 名为 caller 的字段（gorm/redis 用 NoCallerLogger + 字段传调用点）提升到头部 caller 位，
// 不带 key，并与级别同样按 ANSI 上色。
func NewConsoleEncoder(cfg zapcore.EncoderConfig) zapcore.Encoder {
	if cfg.ConsoleSeparator == "" {
		cfg.ConsoleSeparator = "\t"
	}
	lineEnding := cfg.LineEnding
	if cfg.SkipLineEnding {
		lineEnding = ""
	} else if lineEnding == "" {
		lineEnding = zapcore.DefaultLineEnding
	}

	fieldCfg := cfg
	fieldCfg.LevelKey = ""
	fieldCfg.TimeKey = ""
	fieldCfg.NameKey = ""
	fieldCfg.CallerKey = ""
	fieldCfg.FunctionKey = ""
	fieldCfg.MessageKey = ""
	fieldCfg.StacktraceKey = ""
	fieldCfg.LineEnding = ""
	fieldCfg.SkipLineEnding = true

	return &consoleEncoder{
		Encoder:     zapcore.NewJSONEncoder(fieldCfg),
		cfg:         cfg,
		sep:         cfg.ConsoleSeparator,
		lineEnding:  lineEnding,
		callerColor: levelUsesColor(cfg.EncodeLevel),
	}
}

// levelUsesColor 按级别编码器是否输出 ANSI 颜色，决定 caller 是否同样上色，
// 跟随 EncodeLevelType 的选择，不另立开关。
func levelUsesColor(enc zapcore.LevelEncoder) bool {
	if enc == nil {
		return false
	}
	buf := consoleBufPool.Get()
	defer buf.Free()
	head := lineHead{line: buf}
	enc(zapcore.InfoLevel, &head)
	return bytes.IndexByte(buf.Bytes(), 0x1b) >= 0
}

// consoleEncoder 只重写 Clone/EncodeEntry；其余 Add*/Append* 由内嵌的 JSON 编码器
// 兜住接口（With 累积的上下文字段就写进它的缓冲）。
type consoleEncoder struct {
	zapcore.Encoder
	cfg         zapcore.EncoderConfig
	sep         string
	lineEnding  string
	callerColor bool
}

// Clone returns the result.
func (enc *consoleEncoder) Clone() zapcore.Encoder {
	return &consoleEncoder{
		Encoder:     enc.Encoder.Clone(),
		cfg:         enc.cfg,
		sep:         enc.sep,
		lineEnding:  enc.lineEnding,
		callerColor: enc.callerColor,
	}
}

// EncodeEntry formats or converts the value.
func (enc *consoleEncoder) EncodeEntry(ent zapcore.Entry, fields []zapcore.Field) (*buffer.Buffer, error) {
	// gorm/redis 这类 NoCallerLogger 日志把真实调用点作为 caller 字段传进来；
	// 它属于内置字段，提到头部占 caller 位（无 key、随级别上色），不再进 k=v。
	callerIdx := -1
	for i := range fields {
		if fields[i].Key == FieldCaller && fields[i].Type == zapcore.StringType {
			callerIdx = i
			break
		}
	}

	line := consoleBufPool.Get()
	cfg := &enc.cfg
	head := lineHead{line: line, sep: enc.sep}

	if cfg.TimeKey != "" && cfg.EncodeTime != nil && !ent.Time.IsZero() {
		cfg.EncodeTime(ent.Time, &head)
	}
	if cfg.LevelKey != "" && cfg.EncodeLevel != nil {
		cfg.EncodeLevel(ent.Level, &head)
	}
	if ent.LoggerName != "" && cfg.NameKey != "" {
		nameEncoder := cfg.EncodeName
		if nameEncoder == nil {
			nameEncoder = zapcore.FullNameEncoder
		}
		nameEncoder(ent.LoggerName, &head)
	}
	if ent.Caller.Defined {
		if cfg.CallerKey != "" && cfg.EncodeCaller != nil {
			head.color = enc.callerColor
			cfg.EncodeCaller(ent.Caller, &head)
			head.color = false
		}
		if cfg.FunctionKey != "" {
			head.append(ent.Caller.Function)
		}
	}
	if callerIdx >= 0 {
		head.appendColored(fields[callerIdx].String, enc.callerColor)
	}
	if cfg.MessageKey != "" && ent.Message != "" {
		// 消息本身不转义，与 zap console 一致。
		head.append(ent.Message)
	}

	encoded := fields
	if callerIdx >= 0 {
		encoded = make([]zapcore.Field, 0, len(fields)-1)
		encoded = append(encoded, fields[:callerIdx]...)
		encoded = append(encoded, fields[callerIdx+1:]...)
	}
	fbuf, err := enc.Encoder.EncodeEntry(zapcore.Entry{}, encoded)
	if err != nil {
		line.Free()
		return nil, err
	}
	appendKV(line, fbuf.Bytes(), enc.sep)
	fbuf.Free()

	if ent.Stack != "" && cfg.StacktraceKey != "" {
		line.AppendByte('\n')
		line.AppendString(ent.Stack)
	}
	line.AppendString(enc.lineEnding)
	return line, nil
}

// lineHead 把时间/级别/调用点等头部元素按 ConsoleSeparator 直接写进行缓冲，
// 不走 zap console 的中间 slice + fmt.Fprint。
type lineHead struct {
	line  *buffer.Buffer
	sep   string
	n     int
	color bool
}

const (
	ansiCaller = "\x1b[36m"
	ansiReset  = "\x1b[0m"
)

func (h *lineHead) append(s string) {
	if h.n > 0 {
		h.line.AppendString(h.sep)
	}
	if h.color {
		h.line.AppendString(ansiCaller)
		h.line.AppendString(s)
		h.line.AppendString(ansiReset)
	} else {
		h.line.AppendString(s)
	}
	h.n++
}

func (h *lineHead) appendColored(s string, colored bool) {
	h.color = colored
	h.append(s)
	h.color = false
}

// AppendBool performs the operation.
func (h *lineHead) AppendBool(v bool) { h.append(strconv.FormatBool(v)) }

// AppendByteString performs the operation.
func (h *lineHead) AppendByteString(v []byte) { h.append(string(v)) }

// AppendComplex128 performs the operation.
func (h *lineHead) AppendComplex128(v complex128) { h.append(fmt.Sprint(v)) }

// AppendComplex64 performs the operation.
func (h *lineHead) AppendComplex64(v complex64) { h.append(fmt.Sprint(v)) }

// AppendFloat64 performs the operation.
func (h *lineHead) AppendFloat64(v float64) { h.append(strconv.FormatFloat(v, 'g', -1, 64)) }

// AppendFloat32 performs the operation.
func (h *lineHead) AppendFloat32(v float32) { h.append(strconv.FormatFloat(float64(v), 'g', -1, 32)) }

// AppendInt performs the operation.
func (h *lineHead) AppendInt(v int) { h.append(strconv.Itoa(v)) }

// AppendInt64 performs the operation.
func (h *lineHead) AppendInt64(v int64) { h.append(strconv.FormatInt(v, 10)) }

// AppendInt32 performs the operation.
func (h *lineHead) AppendInt32(v int32) { h.append(strconv.FormatInt(int64(v), 10)) }

// AppendInt16 performs the operation.
func (h *lineHead) AppendInt16(v int16) { h.append(strconv.FormatInt(int64(v), 10)) }

// AppendInt8 performs the operation.
func (h *lineHead) AppendInt8(v int8) { h.append(strconv.FormatInt(int64(v), 10)) }

// AppendString performs the operation.
func (h *lineHead) AppendString(v string) { h.append(v) }

// AppendUint performs the operation.
func (h *lineHead) AppendUint(v uint) { h.append(strconv.FormatUint(uint64(v), 10)) }

// AppendUint64 performs the operation.
func (h *lineHead) AppendUint64(v uint64) { h.append(strconv.FormatUint(v, 10)) }

// AppendUint32 performs the operation.
func (h *lineHead) AppendUint32(v uint32) { h.append(strconv.FormatUint(uint64(v), 10)) }

// AppendUint16 performs the operation.
func (h *lineHead) AppendUint16(v uint16) { h.append(strconv.FormatUint(uint64(v), 10)) }

// AppendUint8 performs the operation.
func (h *lineHead) AppendUint8(v uint8) { h.append(strconv.FormatUint(uint64(v), 10)) }

// AppendUintptr performs the operation.
func (h *lineHead) AppendUintptr(v uintptr) { h.append(strconv.FormatUint(uint64(v), 10)) }

// appendKV 把一个 JSON 对象按顶层键拆成 k=v 追加到 line；解析不了就整段原样追加。
func appendKV(line *buffer.Buffer, obj []byte, sep string) {
	if len(obj) < 2 || obj[0] != '{' || obj[len(obj)-1] != '}' {
		return
	}
	end := len(obj) - 1
	i := 1
	first := true
	for i < end {
		if obj[i] != '"' {
			return
		}
		keyEnd := scanJSONString(obj, i)
		if keyEnd < 0 || keyEnd >= end || obj[keyEnd] != ':' {
			return
		}
		valEnd := scanJSONValue(obj, keyEnd+1, end)
		if valEnd < 0 {
			return
		}
		if first {
			if line.Len() > 0 {
				line.AppendString(sep)
			}
			first = false
		} else {
			line.AppendByte(' ')
		}
		line.Write(obj[i+1 : keyEnd-1])
		line.AppendByte('=')
		appendValue(line, obj[keyEnd+1:valEnd])
		i = valEnd
		if i < end && obj[i] == ',' {
			i++
		}
	}
}

// appendValue 追加一个顶层值：字符串去掉引号并还原转义，其它类型原样。
// 不加引号是控制台可读性优先，代价是含空格的字符串值与相邻键之间只能靠空格区分。
// 含控制字符的字符串保留转义形态，否则一条日志会被换行打断。
func appendValue(line *buffer.Buffer, raw []byte) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		line.Write(raw)
		return
	}
	inner := raw[1 : len(raw)-1]
	if bytes.IndexByte(inner, '\\') < 0 {
		line.Write(inner)
		return
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		line.Write(raw)
		return
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			line.Write(inner)
			return
		}
	}
	line.AppendString(s)
}

// scanJSONString 返回 b[i]（必须是 '"'）处字符串的结束引号之后的下标，非法返回 -1。
func scanJSONString(b []byte, i int) int {
	for j := i + 1; j < len(b); j++ {
		switch b[j] {
		case '\\':
			j++
		case '"':
			return j + 1
		}
	}
	return -1
}

// scanJSONValue 返回 [i, end) 内顶层值的结束下标（遇到分隔逗号或 end）。
func scanJSONValue(b []byte, i, end int) int {
	depth := 0
	for j := i; j < end; j++ {
		switch b[j] {
		case '"':
			next := scanJSONString(b, j)
			if next < 0 {
				return -1
			}
			j = next - 1
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				return j
			}
			depth--
		case ',':
			if depth == 0 {
				return j
			}
		}
	}
	return end
}
