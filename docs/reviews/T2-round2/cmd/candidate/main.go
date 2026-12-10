// Command candidate is a small Go reimplementation of GET /accounts/{id}
// from the ledger fixture, using pgx. It is a review probe, not a port.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const accountSQL = "SELECT id, tenant, owner, balance, updated_at FROM accounts WHERE tenant = $1 AND id = $2"

func main() {
	listen := flag.String("listen", "", "address the oracle calls")
	db := flag.String("db", "", "postgres URL")
	flag.Parse()
	if *listen == "" || *db == "" {
		fmt.Fprintln(os.Stderr, "usage: candidate -listen ADDR -db URL")
		os.Exit(2)
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, *db)
	if err != nil {
		fmt.Fprintf(os.Stderr, "candidate: connect: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close(ctx)
	if err := conn.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "candidate: ping: %v\n", err)
		os.Exit(1)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		serveAccount(conn, w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	server := &http.Server{Addr: *listen, Handler: mux}
	if err := server.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "candidate: %v\n", err)
		os.Exit(1)
	}
}

func serveAccount(conn *pgx.Conn, w http.ResponseWriter, r *http.Request) {
	contract(w)
	user, pass, ok := r.BasicAuth()
	if !ok || !known(user, pass) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Realm"`)
		writeJSON(w, http.StatusUnauthorized, `{"error":"unauthorized","message":"authentication required"}`)
		return
	}
	tenant := r.Header.Get("X-Tenant-Id")
	if tenant == "" {
		writeJSON(w, http.StatusBadRequest, `{"error":"missing_tenant","message":"X-Tenant-Id header is required"}`)
		return
	}
	if !tenantRE.MatchString(tenant) {
		writeJSON(w, http.StatusBadRequest, `{"error":"invalid_request","message":"invalid tenant"}`)
		return
	}
	id := r.PathValue("id")
	var owner string
	var balance pgtype.Numeric
	var updated time.Time
	err := conn.QueryRow(r.Context(), accountSQL, tenant, id).Scan(&id, &tenant, &owner, &balance, &updated)
	if err != nil {
		writeJSON(w, http.StatusNotFound, fmt.Sprintf(`{"error":"account_not_found","message":%s}`, jsonString("account "+id+" not found")))
		return
	}
	body := fmt.Sprintf(`{"id":%s,"owner":%s,"balance":%s,"updatedAt":%s}`,
		jsonString(id), jsonString(owner), formatNumeric(balance), jsonString(formatInstant(updated)))
	writeJSON(w, http.StatusOK, body)
}

func known(user, pass string) bool {
	switch user {
	case "alice":
		return pass == "alice-pw"
	case "bob":
		return pass == "bob-pw"
	case "root":
		return pass == "root-pw"
	default:
		return false
	}
}

var tenantRE = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func contract(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate")
	h.Set("Pragma", "no-cache")
	h.Set("Expires", "0")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-XSS-Protection", "0")
	h.Set("Content-Type", "application/json")
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.WriteHeader(status)
	_, _ = ioWrite(w, body)
}

func ioWrite(w http.ResponseWriter, body string) (int, error) {
	return w.Write([]byte(body))
}

func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func formatNumeric(n pgtype.Numeric) string {
	if !n.Valid || n.Int == nil {
		return "null"
	}
	s := n.Int.String()
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	if n.Exp >= 0 {
		s += strings.Repeat("0", int(n.Exp))
	} else {
		scale := int(-n.Exp)
		for len(s) <= scale {
			s = "0" + s
		}
		point := len(s) - scale
		s = s[:point] + "." + s[point:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// formatInstant matches java.time's ISO-8601 instant: no fraction when the
// nanos are zero, otherwise 3, 6 or 9 digits.
func formatInstant(t time.Time) string {
	t = t.UTC()
	base := t.Format("2006-01-02T15:04:05")
	ns := t.Nanosecond()
	if ns == 0 {
		return base + "Z"
	}
	frac := fmt.Sprintf("%09d", ns)
	switch {
	case strings.HasSuffix(frac, "000000"):
		frac = frac[:3]
	case strings.HasSuffix(frac, "000"):
		frac = frac[:6]
	}
	return base + "." + frac + "Z"
}
