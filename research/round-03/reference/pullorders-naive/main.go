package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

type Page struct {
	Orders []map[string]any `json:"orders"`
	Next   string           `json:"next"`
}

func fetch(client *http.Client, u, token string) (*Page, error) {
	var last error
	for i := 0; i < 5; i++ {
		if i > 0 {
			time.Sleep(time.Second)
		}
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			last = fmt.Errorf("status %s", resp.Status)
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
				time.Sleep(time.Duration(s-1) * time.Second)
			}
			resp.Body.Close()
			continue
		}
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("status %s", resp.Status)
		}
		var p Page
		err = json.NewDecoder(resp.Body).Decode(&p)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		return &p, nil
	}
	return nil, last
}

func main() {
	log.SetFlags(0)
	addr := flag.String("url", "", "")
	out := flag.String("out", "orders.jsonl", "")
	timeout := flag.Duration("timeout", 10*time.Second, "")
	flag.Parse()
	token := os.Getenv("ORDERS_TOKEN")
	if token == "" {
		log.Fatal("ORDERS_TOKEN not set")
	}
	client := &http.Client{Timeout: *timeout}
	seen := map[string]bool{}
	var orders []map[string]any
	for u := *addr; u != ""; {
		p, err := fetch(client, u, token)
		if err != nil {
			log.Fatal(err)
		}
		for _, o := range p.Orders {
			id := fmt.Sprint(o["id"])
			if !seen[id] {
				seen[id] = true
				orders = append(orders, o)
			}
		}
		if p.Next == "" {
			break
		}
		base, _ := url.Parse(u)
		next, err := base.Parse(p.Next)
		if err != nil {
			log.Fatal(err)
		}
		u = next.String()
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for _, o := range orders {
		enc.Encode(o)
	}
	f.Close()
	fmt.Printf("%d orders\n", len(orders))
}
