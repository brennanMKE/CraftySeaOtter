// Command bankbook keeps bank transactions from CSV statements in a SQLite database.
package main

import (
	"bufio"
	"database/sql"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `CREATE TABLE IF NOT EXISTS transactions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	date TEXT NOT NULL,
	description TEXT NOT NULL,
	cents INTEGER NOT NULL,
	reference TEXT NOT NULL UNIQUE)`

type record struct {
	date, description, reference string
	cents                        int64
}

func open(path string) (*sql.DB, error) {
	// Immediate transactions take the write lock up front, so that simultaneous
	// imports queue behind the busy timeout instead of failing.
	db, err := sql.Open("sqlite", "file:"+(&pathEscaper{path}).String()+"?_pragma=busy_timeout(60000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

type pathEscaper struct{ p string }

func (e *pathEscaper) String() string {
	return strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(e.p)
}

var amountPattern = regexp.MustCompile(`^([-+]?)(\d{1,3}(?:,\d{3})+|\d+)?(?:\.(\d{1,2})?)?$`)

func parseAmount(s string) (int64, error) {
	bad := fmt.Errorf("%q is not an amount", s)
	t := strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg = true
		t = t[1 : len(t)-1]
		if strings.HasPrefix(t, "-") || strings.HasPrefix(t, "+") {
			return 0, bad
		}
	}
	m := amountPattern.FindStringSubmatch(t)
	if m == nil || m[2]+m[3] == "" {
		return 0, bad
	}
	frac := (m[3] + "00")[:2]
	n, err := strconv.ParseInt(strings.ReplaceAll(m[2], ",", "")+frac, 10, 64)
	if err != nil {
		return 0, bad
	}
	if neg || m[1] == "-" {
		n = -n
	}
	return n, nil
}

func formatCents(c int64) string {
	sign := ""
	u := uint64(c)
	if c < 0 {
		sign, u = "-", -u
	}
	return fmt.Sprintf("%s%d.%02d", sign, u/100, u%100)
}

func parseDate(s string) (string, error) {
	t := strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", "01/02/2006", "1/2/2006"} {
		if d, err := time.Parse(layout, t); err == nil {
			return d.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("%q is not a date", s)
}

func readStatement(in io.Reader) ([]record, error) {
	br := bufio.NewReader(in)
	if b, _ := br.Peek(3); string(b) == "\xef\xbb\xbf" {
		br.Discard(3)
	}
	r := csv.NewReader(br)
	header, err := r.Read()
	if err == io.EOF {
		return nil, errors.New("the file is empty")
	}
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(h))
		if _, dup := col[h]; !dup {
			col[h] = i
		}
	}
	for _, c := range []string{"date", "description", "amount", "reference"} {
		if _, ok := col[c]; !ok {
			return nil, fmt.Errorf("line 1: there is no %q column", c)
		}
	}
	var out []record
	for {
		row, err := r.Read()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err // csv errors carry the line number
		}
		line, _ := r.FieldPos(0)
		rec := record{description: row[col["description"]], reference: strings.TrimSpace(row[col["reference"]])}
		if rec.date, err = parseDate(row[col["date"]]); err == nil {
			rec.cents, err = parseAmount(row[col["amount"]])
		}
		if err == nil && rec.reference == "" {
			err = errors.New("the reference is empty")
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		out = append(out, rec)
	}
}

func importFile(db *sql.DB, name string) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	recs, err := readStatement(f)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, err := tx.Prepare(`INSERT INTO transactions(date, description, cents, reference) VALUES(?,?,?,?) ON CONFLICT(reference) DO NOTHING`)
	if err != nil {
		return err
	}
	defer st.Close()
	added := 0
	for _, r := range recs {
		res, err := st.Exec(r.date, r.description, r.cents, r.reference)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		added += int(n)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("imported %d, skipped %d\n", added, len(recs)-added)
	return nil
}

func each(db *sql.DB, month string, fn func(record) error) error {
	rows, err := db.Query(`SELECT date, description, cents, reference FROM transactions
		WHERE ?1 = '' OR substr(date, 1, 7) = ?1 ORDER BY date, id`, month)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r record
		if err := rows.Scan(&r.date, &r.description, &r.cents, &r.reference); err != nil {
			return err
		}
		if err := fn(r); err != nil {
			return err
		}
	}
	return rows.Err()
}

func export(db *sql.DB, name string) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), ".bankbook-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	w := csv.NewWriter(tmp)
	w.Write([]string{"date", "description", "amount", "reference"})
	err = each(db, "", func(r record) error {
		return w.Write([]string{r.date, r.description, formatCents(r.cents), r.reference})
	})
	if err != nil {
		return err
	}
	w.Flush()
	if err := errors.Join(w.Error(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), name)
}

func run() error {
	path := flag.String("db", "", "database file")
	flag.Parse()
	usage := errors.New("usage: bankbook -db FILE import CSV | balance | list [-month YYYY-MM] | export CSV")
	args := flag.Args()
	if *path == "" || len(args) == 0 {
		return usage
	}
	db, err := open(*path)
	if err != nil {
		return err
	}
	defer db.Close()
	switch cmd := args[0]; {
	case cmd == "import" && len(args) == 2:
		return importFile(db, args[1])
	case cmd == "export" && len(args) == 2:
		return export(db, args[1])
	case cmd == "balance" && len(args) == 1:
		var sum int64
		if err := db.QueryRow(`SELECT coalesce(sum(cents), 0) FROM transactions`).Scan(&sum); err != nil {
			return err
		}
		fmt.Println(formatCents(sum))
		return nil
	case cmd == "list":
		fs := flag.NewFlagSet("list", flag.ContinueOnError)
		month := fs.String("month", "", "only this month, YYYY-MM")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *month != "" {
			if _, err := time.Parse("2006-01", *month); err != nil {
				return fmt.Errorf("%q is not a month like 2025-03", *month)
			}
		}
		out := bufio.NewWriter(os.Stdout)
		if err := each(db, *month, func(r record) error {
			_, err := fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", r.date, formatCents(r.cents), r.reference, r.description)
			return err
		}); err != nil {
			return err
		}
		return out.Flush()
	}
	return usage
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bankbook:", err)
		os.Exit(1)
	}
}
