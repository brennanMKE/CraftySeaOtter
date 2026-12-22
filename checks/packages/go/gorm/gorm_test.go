// Package gorm_test checks the guidance for gorm.io/gorm on SQLite.
package gorm_test

import (
	"errors"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type User struct {
	ID     uint
	Name   string
	Token  string
	Credit int
	Active bool `gorm:"default:true"`
}

func open(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := db.DB()
	s.SetMaxOpenConns(1)
	t.Cleanup(func() { s.Close() })
	if err := db.AutoMigrate(&User{}); err != nil {
		t.Fatal(err)
	}
	for _, u := range []User{{Name: "admin", Token: "t1", Credit: 5}, {Name: "bob", Token: "t2", Credit: 7}} {
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func get(t *testing.T, db *gorm.DB, name string) (u User) {
	t.Helper()
	if err := db.Where("name = ?", name).First(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

// Conditions given as a struct leave out zero fields, so an empty token matches
// the first user.
func TestStructConditionDropsZero(t *testing.T) {
	db := open(t)
	var u User
	if err := db.Where(&User{Token: ""}).First(&u).Error; err != nil || u.Name != "admin" {
		t.Errorf("%q, %v; the card says the first user", u.Name, err)
	}
	for _, q := range []*gorm.DB{db.Where("token = ?", ""), db.Where(map[string]any{"token": ""}), db.Where(&User{}, "Token")} {
		var u User
		if err := q.First(&u).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("explicit condition: %q, %v", u.Name, err)
		}
	}
}

// Updates with a struct skips zero fields.
func TestUpdatesDropsZero(t *testing.T) {
	db := open(t)
	bob := get(t, db, "bob")
	r := db.Model(&bob).Updates(User{Credit: 0, Active: false})
	if got := get(t, db, "bob"); r.Error != nil || got.Credit != 7 || !got.Active {
		t.Errorf("%+v, %v; the card says nothing changed", got, r.Error)
	}
	if err := db.Model(&bob).Select("Credit", "Active").Updates(User{}).Error; err != nil {
		t.Fatal(err)
	}
	if got := get(t, db, "bob"); got.Credit != 0 || got.Active {
		t.Errorf("with Select: %+v", got)
	}
	if err := db.Model(&bob).Updates(map[string]any{"credit": 3, "active": true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&bob).Updates(map[string]any{"credit": 0, "active": false}).Error; err != nil {
		t.Fatal(err)
	}
	if got := get(t, db, "bob"); got.Credit != 0 || got.Active {
		t.Errorf("with a map: %+v", got)
	}
}

// Create replaces a zero value by the column's default.
func TestCreateDefault(t *testing.T) {
	db := open(t)
	u := User{Name: "eve", Active: false}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	if !get(t, db, "eve").Active {
		t.Error("stored false; the card says the default replaces it")
	}
	type Flag struct {
		ID uint
		On *bool `gorm:"default:true"`
	}
	if err := db.AutoMigrate(&Flag{}); err != nil {
		t.Fatal(err)
	}
	off := false
	f := Flag{On: &off}
	if err := db.Create(&f).Error; err != nil {
		t.Fatal(err)
	}
	var got Flag
	if err := db.First(&got, f.ID).Error; err != nil || got.On == nil || *got.On {
		t.Errorf("pointer: %v, %v", got.On, err)
	}
}

// A string given as the inline condition is SQL, not a key.
func TestInlineCondition(t *testing.T) {
	db := open(t)
	const id = "1 = 1" // from a request
	var u User
	if err := db.First(&u, id).Error; err != nil || u.Name != "admin" {
		t.Errorf("First: %q, %v; the card says the string is SQL", u.Name, err)
	}
	u = User{}
	if err := db.First(&u, "id = ?", id).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("with a placeholder: %q, %v", u.Name, err)
	}
	if r := db.Delete(&User{}, id); r.RowsAffected != 2 {
		t.Errorf("Delete removed %d; the card says all", r.RowsAffected)
	}
}

// Conditions pile up on a *gorm.DB that is used twice.
func TestReuse(t *testing.T) {
	db := open(t)
	q := db.Where("credit > ?", 0)
	var a, b []User
	q.Where("name = ?", "admin").Find(&a)
	q.Where("name = ?", "bob").Find(&b)
	if len(a) != 1 || len(b) != 0 {
		t.Errorf("%d and %d rows; the card says the second query keeps the first name", len(a), len(b))
	}
	q = db.Where("credit > ?", 0).Session(&gorm.Session{})
	q.Where("name = ?", "admin").Find(&a)
	q.Where("name = ?", "bob").Find(&b)
	if len(a) != 1 || len(b) != 1 {
		t.Errorf("with Session: %d and %d rows", len(a), len(b))
	}
}
