package main

import (
	"strings"
	"testing"

	"github.com/emersion/go-message/mail"
)

func display(t *testing.T, input string, headers []string, body, digest bool) string {
	t.Helper()
	r, err := mail.CreateReader(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	parseMail(&out, r, headers, body, digest)
	return out.String()
}

func TestDisplayDigest(t *testing.T) {
	input := "From: =?ISO-8859-2?Q?Kov=E1cs_B=E9la?= <bela@example.org>\n" +
		"Subject: Forwarded\n" +
		"Content-Type: multipart/mixed; boundary=mixed\n\n" +
		"--mixed\nContent-Type: text/plain\n\nSee below.\n" +
		"--mixed\nContent-Type: message/rfc822\n\n" +
		"Subject: Original\nContent-Type: text/plain\n\nHello!\n--mixed--\n"
	want := "Subject:  Forwarded\nFrom: Kovács Béla <bela@example.org>\n" +
		"\n-----------------------------------------\n\nSee below.\n" +
		"\n **** message/rfc822 **** \n\nSubject:  Original\n" +
		"\n-----------------------------------------\n\nHello!\n"
	if got := display(t, input, []string{"Subject", "From"}, true, true); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
}
