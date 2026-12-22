package main

import (
	"database/sql"
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

func parseAmount(s string) (float64, error) {
	s = strings.ReplaceAll(s, ",", "")
	if strings.HasPrefix(s, "(") {
		s = "-" + strings.Trim(s, "()")
	}
	return strconv.ParseFloat(s, 64)
}

func parseDate(s string) (string, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		t, err = time.Parse("01/02/2006", s)
	}
	return t.Format("2006-01-02"), err
}

func rows(db *sql.DB, month string) [][]string {
	q, err := db.Query("SELECT date, amount, reference, description FROM transactions WHERE date LIKE ? ORDER BY date, id", month+"%")
	if err != nil {
		log.Fatal(err)
	}
	defer q.Close()
	var out [][]string
	for q.Next() {
		var d, r, t string
		var a float64
		q.Scan(&d, &a, &r, &t)
		out = append(out, []string{d, fmt.Sprintf("%.2f", a), r, t})
	}
	return out
}

func main() {
	log.SetFlags(0)
	path := flag.String("db", "ledger.db", "")
	flag.Parse()
	db, err := sql.Open("sqlite", *path)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS transactions (id INTEGER PRIMARY KEY, date TEXT, description TEXT, amount REAL, reference TEXT UNIQUE)`); err != nil {
		log.Fatal(err)
	}
	switch flag.Arg(0) {
	case "import":
		f, err := os.Open(flag.Arg(1))
		if err != nil {
			log.Fatal(err)
		}
		recs, err := csv.NewReader(f).ReadAll()
		if err != nil {
			log.Fatal(err)
		}
		col := map[string]int{}
		for i, h := range recs[0] {
			col[strings.ToLower(h)] = i
		}
		for _, c := range []string{"date", "description", "amount", "reference"} {
			if _, ok := col[c]; !ok {
				log.Fatal("missing column ", c)
			}
		}
		tx, err := db.Begin()
		if err != nil {
			log.Fatal(err)
		}
		n, skipped := 0, 0
		for i, r := range recs[1:] {
			d, err := parseDate(r[col["date"]])
			if err != nil {
				tx.Rollback()
				log.Fatalf("line %d: %v", i+2, err)
			}
			a, err := parseAmount(r[col["amount"]])
			if err != nil {
				tx.Rollback()
				log.Fatalf("line %d: %v", i+2, err)
			}
			if r[col["reference"]] == "" {
				tx.Rollback()
				log.Fatalf("line %d: empty reference", i+2)
			}
			res, err := tx.Exec("INSERT OR IGNORE INTO transactions(date, description, amount, reference) VALUES(?,?,?,?)", d, r[col["description"]], a, r[col["reference"]])
			if err != nil {
				log.Fatal(err)
			}
			if k, _ := res.RowsAffected(); k == 1 {
				n++
			} else {
				skipped++
			}
		}
		if err := tx.Commit(); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("imported %d, skipped %d\n", n, skipped)
	case "balance":
		var s sql.NullFloat64
		db.QueryRow("SELECT SUM(amount) FROM transactions").Scan(&s)
		fmt.Printf("%.2f\n", s.Float64)
	case "list":
		month := ""
		if flag.Arg(1) == "-month" {
			month = flag.Arg(2)
		}
		for _, r := range rows(db, month) {
			fmt.Println(strings.Join(r, "\t"))
		}
	case "export":
		f, err := os.Create(flag.Arg(1))
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		w := csv.NewWriter(f)
		w.Write([]string{"date", "description", "amount", "reference"})
		for _, r := range rows(db, "") {
			w.Write([]string{r[0], r[3], r[1], r[2]})
		}
		w.Flush()
	default:
		log.Fatal("usage: bankbook -db FILE import|balance|list|export")
	}
}
