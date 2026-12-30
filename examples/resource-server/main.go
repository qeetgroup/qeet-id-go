// Command resource-server protects an HTTP API with Qeet ID access tokens,
// verified locally against Qeet ID's published signing keys.
//
// QEETID_AUDIENCE is the API's resource identifier, registered in your
// organization (client.OAuthResources), which your applications pass as
// Resource when they get their tokens. QEETID_ORGANIZATION_ID is your
// organization's ID: every organization's tokens share one issuer, so the
// verifier accepts only yours.
//
//	QEETID_ORGANIZATION_ID=... QEETID_AUDIENCE=https://api.example.com go run ./examples/resource-server
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	qeetid "github.com/qeetgroup/qeet-id-go"
	"github.com/qeetgroup/qeet-id-go/jwt"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// The issuer is in Qeet ID's discovery document; read it once at start-up.
	client, err := qeetid.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	meta, err := client.OAuth.Discover(ctx)
	if err != nil {
		log.Fatal(err)
	}

	v, err := jwt.NewVerifier(meta.Issuer, os.Getenv("QEETID_AUDIENCE"),
		jwt.WithOrganizations(os.Getenv("QEETID_ORGANIZATION_ID")),
		jwt.WithJWKSURL(meta.JWKSURI))
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /invoices", v.Middleware(jwt.RequireScope("invoices.read")(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			claims, _ := jwt.ClaimsFromContext(r.Context())
			fmt.Fprintf(w, "invoices of organization %s for user %s\n", claims.OrganizationID, claims.UserID)
		}))))

	srv := &http.Server{Addr: ":8081", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
