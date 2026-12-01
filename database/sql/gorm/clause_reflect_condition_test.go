package gorm

import (
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
	"gorm.io/gorm/utils/tests"
)

type Report struct {
	gorm.Model
}

type ReportList struct {
	PaginationEmbedded
	LoadingTime *Range[time.Time]
	UserId      int `sqlcond:"-"`
	CarId       int `sqlcond:"emptyvalid"`
	TaskId      int
	Or          Condition `sqlcond:"or"`
	Embedded    Condition `sqlcond:"embedded"`
	And         Condition
}

type Condition struct {
	UserId int
	CarId  int `sqlcond:"operate:>"`
	TaskId int `sqlcond:"<"`
	Expr   int `sqlcond:"operate:id = ?;emptyvalid"`
}

func TestConditionsBy(t *testing.T) {
	var db, err = gorm.Open(tests.DummyDialector{}, &gorm.Config{
		NamingStrategy: schema.NamingStrategy{
			SingularTable: true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	condition := ConditionsBy(&ReportList{
		LoadingTime: &Range[time.Time]{
			Field: "loading_time",
			Begin: time.Now(),
			End:   time.Now(),
		}, UserId: 1, Or: Condition{UserId: 1, CarId: 1, TaskId: 1}, Embedded: Condition{UserId: 1, CarId: 1, TaskId: 1}, And: Condition{
			UserId: 1,
			CarId:  1,
			TaskId: 1,
			Expr:   2,
		}})

	t.Log(db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		var reports []*Report
		return tx.Clauses(condition...).Find(&reports)
	}))
}

func TestConditionsByCachesMetadataNotValues(t *testing.T) {
	type request struct {
		UserID  uint64
		RoomID  uint64 `sqlcond:"operate:>"`
		Status  int32  `sqlcond:"operate:=;emptyvalid"`
		Ignored string `sqlcond:"-"`
	}
	first := ConditionsBy(&request{UserID: 1, RoomID: 2, Status: 3, Ignored: "x"})
	if len(first) != 3 {
		t.Fatalf("len(ConditionsBy) = %d, want 3", len(first))
	}
	userID, ok := first[0].(clause.Eq)
	if !ok || userID.Column != "user_id" || userID.Value != uint64(1) {
		t.Fatalf("first condition = %#v", first[0])
	}
	roomID, ok := first[1].(clause.Gt)
	if !ok || roomID.Column != "room_id" || roomID.Value != uint64(2) {
		t.Fatalf("second condition = %#v", first[1])
	}
	status, ok := first[2].(clause.Eq)
	if !ok || status.Column != "status" || status.Value != int32(3) {
		t.Fatalf("third condition = %#v", first[2])
	}

	second := ConditionsBy(&request{UserID: 10, RoomID: 20, Status: 30, Ignored: "y"})
	userID, ok = second[0].(clause.Eq)
	if !ok || userID.Value != uint64(10) {
		t.Fatalf("cached metadata leaked values: %#v", second[0])
	}
}

func BenchmarkConditionsBy(b *testing.B) {
	req := &ReportList{
		UserId:   1001,
		Or:       Condition{UserId: 1, CarId: 2, TaskId: 3},
		Embedded: Condition{UserId: 4, CarId: 5, TaskId: 6},
		And:      Condition{UserId: 7, CarId: 8, TaskId: 9, Expr: 10},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ConditionsBy(req)
	}
}
