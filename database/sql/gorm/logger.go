/*
 * Copyright 2024 hopeio. All rights reserved.
 * Licensed under the MIT License that can be found in the LICENSE file.
 * @Created by jyb
 */

package gorm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	logx "github.com/hopeio/gox/log"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils"
)

type Logger struct {
	*zap.Logger
	*logger.Config
}

// NewLogger creates a new instance.
func NewLogger(loger *zap.Logger, conf *logger.Config) logger.Interface {
	if conf == nil {
		conf = &logger.Config{LogLevel: logger.Warn}
	}
	loger = loger.With(zap.String("component", "gorm"))
	return &Logger{Logger: loger, Config: conf}
}

// LogMode returns a clone and raises the logx.Logger level to match gorm LogLevel.
func (l *Logger) LogMode(level logger.LogLevel) logger.Interface {
	lc := *l.Config
	lc.LogLevel = level
	l.Config = &lc
	return &Logger{Logger: l.Logger, Config: &lc}
}

// Info print info
func (l *Logger) Info(ctx context.Context, msg string, data ...any) {
	if l.LogLevel < logger.Info {
		return
	}
	if l.Core().Enabled(zapcore.InfoLevel) {
		l.Logger.Info(fmt.Sprintf(strings.TrimRight(msg, "\n"), data...), logx.Context(ctx))
	}
}

// Warn print warn messages
func (l *Logger) Warn(ctx context.Context, msg string, data ...any) {
	if l.LogLevel < logger.Warn {
		return
	}
	if l.Core().Enabled(zapcore.WarnLevel) {
		l.Logger.Warn(fmt.Sprintf(strings.TrimRight(msg, "\n"), data...), logx.Context(ctx))
	}
}

// Error print error messages
func (l *Logger) Error(ctx context.Context, msg string, data ...any) {
	if l.LogLevel < logger.Error {
		return
	}
	if l.Core().Enabled(zapcore.ErrorLevel) {
		l.Logger.Error(fmt.Sprintf(strings.TrimRight(msg, "\n"), data...), logx.Context(ctx))
	}
}

// Trace performs the operation.
func (l *Logger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if l.LogLevel <= logger.Silent {
		return
	}
	elapsed := time.Since(begin)
	elapsedms := zap.Float64("elapsedms", float64(elapsed.Nanoseconds())/1e6)
	level := logger.Info
	msg := "SQL"
	var canceled, deadline bool
	if err != nil {
		canceled = errors.Is(err, context.Canceled)
		deadline = errors.Is(err, context.DeadlineExceeded)
	}
	switch {
	case canceled || deadline:
		// Client disconnect / deadline: not a DB fault; keep at Info to avoid ERROR spam.
		if canceled {
			msg = "SQL canceled"
		} else {
			msg = "SQL deadline exceeded"
		}
	case err != nil:
		level = logger.Error
		msg = "SQL execution failed"
	case elapsed > l.SlowThreshold && l.SlowThreshold != 0:
		level = logger.Warn
		msg = fmt.Sprintf("SLOW SQL >= %v", l.SlowThreshold)
	}
	if l.LogLevel < level {
		return
	}
	zapLevel := zapcore.Level(4 - level)
	if !l.Core().Enabled(zapLevel) {
		return
	}
	sql, rows := fc()
	sqlField := zap.String("sql", sql)
	rowsField := zap.Int64("rows", rows)
	caller := zap.String("caller", utils.FileWithLineNum())
	fields := make([]zap.Field, 0, 6)
	fields = append(fields, elapsedms)
	if err != nil {
		fields = append(fields, zap.Error(err))
	}
	fields = append(fields, sqlField, rowsField, caller, logx.Context(ctx))
	entry := l.Check(zapLevel, msg)
	entry.Write(fields...)
}

// ParamsFilter implements gorm's optional logger.ParamsFilter (checked by type
// assertion in gorm/callbacks.go): with ParameterizedQueries enabled, bound values
// are dropped so the SQL log keeps only placeholders. Statements without bound
// variables are unaffected either way.
//
// Without the flag this is a passthrough, so existing output stays identical.
func (l *Logger) ParamsFilter(_ context.Context, sql string, params ...any) (string, []any) {
	if l.Config == nil || !l.Config.ParameterizedQueries {
		return sql, params
	}
	return sql, nil
}
