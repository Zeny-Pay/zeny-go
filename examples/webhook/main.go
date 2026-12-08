// Command webhook creates a payment link and fulfils the order when Zeny
// reports it paid. Run with ZENY_SECRET_KEY and ZENY_WEBHOOK_SECRET set.
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Zeny-Pay/zeny-go"
)

func main() {
	client, err := zeny.New(os.Getenv("ZENY_SECRET_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	orderRef := fmt.Sprintf("ORDER-%d", time.Now().Unix()) // a real shop uses its order number
	link, err := client.PaymentLinks.Create(context.Background(), &zeny.CreatePaymentLinkParams{
		Name:        "Order #1007",
		Amount:      zeny.IDR("150000"),
		MaxPayments: 1,
		Reference:   orderRef, // your order number, unique in the project
	}, &zeny.RequestOptions{IdempotencyKey: orderRef + "-link-1"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("send the payer to", link.URL)

	http.HandleFunc("/webhooks/zeny", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "read", http.StatusBadRequest)
			return
		}
		event, err := zeny.ConstructEvent(body, r.Header, os.Getenv("ZENY_WEBHOOK_SECRET"))
		if err != nil { // every ConstructEvent error matches zeny.ErrSignatureVerification
			http.Error(w, "bad signature", http.StatusBadRequest)
			return
		}
		if event.Type != zeny.EventPaymentPaid {
			w.WriteHeader(http.StatusOK) // skip types you do not handle
			return
		}
		sent, err := event.Payment()
		if err != nil {
			http.Error(w, "bad event", http.StatusBadRequest)
			return
		}
		// Re-read the payment: the API, not the webhook body, is the source of truth.
		payment, err := client.Payments.Retrieve(r.Context(), sent.ID)
		if err != nil {
			http.Error(w, "retry later", http.StatusInternalServerError) // Zeny retries
			return
		}
		if payment.Status == zeny.PaymentPaid && payment.PaymentLinkReference == orderRef && payment.AmountReceived != nil {
			// Mark the order paid once: store event.ID under a unique constraint.
			log.Printf("order %s paid: %s %s", orderRef, payment.AmountReceived.Value, payment.AmountReceived.Currency)
		}
		w.WriteHeader(http.StatusOK)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
