/*
 * Copyright 2024 hopeio. All rights reserved.
 * Licensed under the MIT License that can be found in the LICENSE file.
 * @Created by jyb
 */

package gorm

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type Letter int

func (l Letter) String() string {
	switch l {
	case A:
		return "A"
	case B:
		return "B"
	default:
		return "C"
	}
}

const (
	A Letter = 1 + iota
	B
	C
)

type Foo struct {
	Id     int
	Letter Letter
}

func TestLogger(t *testing.T) {
	t.Skip("requires initialized gorm.DB; placeholder smoke test")
	db := gorm.DB{}
	var foos []Foo
	db.Where("letter=?", A).Find(&foos)
}

func TestLoggerTrace(t *testing.T) {
	dbErr := errors.New("db down")
	tests := []struct {
		name          string
		err           error
		begin         time.Time
		slowThreshold time.Duration
		wantLevel     zapcore.Level
		wantMsg       string
		wantErr       bool
	}{
		{
			name:      "info",
			begin:     time.Now(),
			wantLevel: zapcore.InfoLevel,
			wantMsg:   "SQL",
		},
		{
			name:      "canceled",
			err:       context.Canceled,
			begin:     time.Now(),
			wantLevel: zapcore.InfoLevel,
			wantMsg:   "SQL canceled",
			wantErr:   true,
		},
		{
			name:      "deadline",
			err:       context.DeadlineExceeded,
			begin:     time.Now(),
			wantLevel: zapcore.InfoLevel,
			wantMsg:   "SQL deadline exceeded",
			wantErr:   true,
		},
		{
			name:      "error",
			err:       dbErr,
			begin:     time.Now(),
			wantLevel: zapcore.ErrorLevel,
			wantMsg:   "SQL execution failed",
			wantErr:   true,
		},
		{
			name:          "slow",
			begin:         time.Now().Add(-2 * time.Second),
			slowThreshold: time.Second,
			wantLevel:     zapcore.WarnLevel,
			wantMsg:       "SLOW SQL >= 1s",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.DebugLevel)
			l := NewLogger(zap.New(core), &gormlogger.Config{
				LogLevel:      gormlogger.Info,
				SlowThreshold: tt.slowThreshold,
			})

			calls := 0
			l.Trace(context.Background(), tt.begin, func() (string, int64) {
				calls++
				return "SELECT 1", 1
			}, tt.err)

			if calls != 1 {
				t.Fatalf("fc calls = %d, want 1", calls)
			}
			entries := logs.All()
			if len(entries) != 1 {
				t.Fatalf("logged %d entries, want 1", len(entries))
			}
			entry := entries[0]
			if entry.Level != tt.wantLevel {
				t.Fatalf("level = %v, want %v", entry.Level, tt.wantLevel)
			}
			if entry.Message != tt.wantMsg {
				t.Fatalf("message = %q, want %q", entry.Message, tt.wantMsg)
			}
			sqlField, ok := fieldByKey(entry.Context, "sql")
			if !ok || sqlField.Type != zapcore.StringType || sqlField.String != "SELECT 1" {
				t.Fatalf("sql field = %#v, want SELECT 1", sqlField)
			}
			errField, hasErr := fieldByKey(entry.Context, "error")
			if hasErr != tt.wantErr {
				t.Fatalf("error field present = %v, want %v", hasErr, tt.wantErr)
			}
			if tt.wantErr && (errField.Type != zapcore.ErrorType || errField.Interface != tt.err) {
				t.Fatalf("error field = %#v, want %v", errField, tt.err)
			}
		})
	}
}

func fieldByKey(fields []zapcore.Field, key string) (zapcore.Field, bool) {
	for _, field := range fields {
		if field.Key == key {
			return field, true
		}
	}
	return zapcore.Field{}, false
}
