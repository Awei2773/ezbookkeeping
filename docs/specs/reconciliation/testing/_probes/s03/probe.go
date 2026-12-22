package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
)

type M = map[string]any

func main() {
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		panic(e)
	}
	fmt.Println("http://" + l.Addr().String())
	var mu sync.Mutex
	commands := map[string]M{}
	fingerprints := map[string]string{}
	paid := false
	http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path
		fail := func(n, code int, msg string) {
			w.WriteHeader(n)
			json.NewEncoder(w).Encode(M{"success": false, "errorCode": code, "errorMessage": msg, "path": path})
		}
		ok := func(v M) { json.NewEncoder(w).Encode(M{"success": true, "result": v}) }
		if r.Header.Get("Authorization") != "Bearer demo" {
			fail(401, 202001, "unauthorized")
			return
		}
		q := r.URL.Query()
		const base = "/api/v1/reconciliation/batches/"
		switch path {
		case "/api/v1/transactions/get.json":
			id := q.Get("id")
			if !paid || (id != "901" && id != "902") {
				fail(400, 990006, "missing")
				return
			}
			a, amount := "11", 5000
			if id == "902" {
				a = "12"
				amount = 2500
			}
			ok(M{"id": id, "sourceAccountId": a, "sourceAmount": amount, "time": 1772755200, "type": 3, "categoryId": "31"})
			return
		case base + "progress.json":
			rid, cid := q.Get("requestId"), q.Get("commandId")
			if (rid == "") == (cid == "") {
				fail(400, 990001, "locator")
				return
			}
			if rid == "" {
				rid = strings.TrimPrefix(cid, "cmd-")
				if cid != "cmd-"+rid {
					fail(404, 990004, "missing")
					return
				}
			}
			if commands[rid] == nil {
				fail(404, 990004, "missing")
				return
			}
			ok(commands[rid])
			return
		case base + "commit.json", base + "retry.json":
		default:
			fail(404, 990004, "missing")
			return
		}
		var x struct {
			RequestId  string
			BatchId    string
			CommandId  string
			PreviewRev int
			EventIds   []string
		}
		if json.NewDecoder(r.Body).Decode(&x) != nil || x.RequestId == "" || len(x.EventIds) != 1 || x.EventIds[0] != "pay" {
			fail(400, 990001, "invalid")
			return
		}
		id := x.RequestId
		data, _ := json.Marshal(x)
		sig := path + string(data)
		if v := commands[id]; v != nil {
			if fingerprints[id] != sig {
				fail(409, 990002, "conflict")
			} else {
				ok(v)
			}
			return
		}
		retry := path == base+"retry.json"
		if retry {
			if x.CommandId != "cmd-a" || commands["a"] == nil || paid {
				fail(409, 990003, "not retryable")
				return
			}
			paid = true
		} else if x.BatchId != "early" || x.PreviewRev != 1 {
			fail(409, 990003, "stale")
			return
		}
		counts := map[string]int{"total": 1, "failed": 0, "queued": 0, "stale": 0, "stopped": 0, "running": 0, "waiting": 0, "succeeded": 0}
		state := "partial"
		item := M{"eventId": "pay", "state": "failed", "reason": "WRITE_ROLLED_BACK", "transactionIds": []string{}, "reused": false}
		if paid {
			state = "completed"
			item = M{"eventId": "pay", "state": "succeeded", "transactionIds": []string{"901", "902"}, "reused": !retry}
		}
		counts[item["state"].(string)] = 1
		result := M{"requestId": id, "commandId": "cmd-" + id, "batchId": "early", "state": state, "counts": counts, "items": []M{item}}
		commands[id] = result
		fingerprints[id] = sig
		ok(result)
	}))
}
