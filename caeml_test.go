package main

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/emersion/go-message/mail"
)

func displayErr(t *testing.T, input string, headers []string, body, digest bool) (string, string) {
	t.Helper()
	r, err := mail.CreateReader(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	parseMail(&out, &errOut, r, headers, body, digest)
	return out.String(), errOut.String()
}

func display(t *testing.T, input string, headers []string, body, digest bool) string {
	t.Helper()
	out, errOut := displayErr(t, input, headers, body, digest)
	if errOut != "" {
		t.Fatalf("unexpected stderr: %q", errOut)
	}
	return out
}

func TestDisplayHeaderControls(t *testing.T) {
	// The encoded From name ends with BEL (0x07).
	input := "From: =?ISO-8859-2?Q?Kov=E1cs_B=E9la=07?= <bela@example.org>\n" +
		"Subject: =?UTF-8?Q?One=0D=0ATwo=1B?=\n" +
		"X-Note: =?UTF-8?Q?One=09Two=00Three?=\n\n"
	want := "From: Kovács Béla <bela@example.org>\nSubject:  OneTwo\nX-Note: One TwoThree\n"
	if got := display(t, input, []string{"From", "Subject", "X-Note"}, false, false); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
}

func TestDisplayMailboxes(t *testing.T) {
	input := "From: =?ISO-8859-2?Q?Kov=E1cs=2C_B=E9la?= <bela@example.org>\n" +
		`To: "Dr. Nagy Éva" <eva@example.org>, "Kis István \"Pista\\Pisti\"" <istvan@example.org>, ` +
		`"borbala kata"@example.org` + "\nReply-To: kata@example.org\n\n"
	want := `From: "Kovács, Béla" <bela@example.org>` + "\n" +
		`To: "Dr. Nagy Éva" <eva@example.org>, "Kis István \"Pista\\Pisti\"" <istvan@example.org>, ` +
		`<"borbala kata"@example.org>` + "\nReply-To: <kata@example.org>\n"
	if got := display(t, input, []string{"From", "To", "Reply-To"}, false, false); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
}

func TestDisplayRepeatedHeaders(t *testing.T) {
	input := "Cc: bela@example.org\nCc: eszter@example.org, kata@example.org\n" +
		"X-Note: One\n continued\nX-Note: Two\n\n"
	want := "X-Note: One continued, Two\nCc: <bela@example.org>, <eszter@example.org>, <kata@example.org>\n"
	if got := display(t, input, []string{"X-Note", "Cc"}, false, false); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
}

func TestDisplayMissingAndEmptyHeaders(t *testing.T) {
	input := "Cc:\nDate:\nX-Empty:\n\n"
	want := "Cc: \nDate:  \nX-Empty: \n"
	headers := []string{"Cc", "Date", "Subject", "X-Missing", "X-Empty"}
	if got := display(t, input, headers, false, false); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
}

func TestDisplayBodyControls(t *testing.T) {
	input := "Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"First\r\n\r\n\tSecond\rThird\x1b\x07\u200d\u0080"
	want := "\n-----------------------------------------\n\nFirst\n\n\tSecondThird\u200d\n"
	if got := display(t, input, nil, true, false); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
}

func TestDisplayDiagnostics(t *testing.T) {
	input := "From: not-an-address\nDate: someday\nSubject: Ebéd\n" +
		"Content-Type: multipart/mixed; boundary=mixed\n\n" +
		"--mixed\nContent-Type: text/plain\n\nJó étvágyat!\n"
	got, errOut := displayErr(t, input, []string{"From", "Date", "Subject"}, true, false)
	want := "Subject:  Ebéd\n\n-----------------------------------------\n\nJó étvágyat!\n"
	if got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
	for _, wantErr := range []string{"From:", "Date:", "unexpected EOF", "NextPart"} {
		if !strings.Contains(errOut, wantErr) {
			t.Errorf("stderr = %q; want %q", errOut, wantErr)
		}
	}
	var sanitized strings.Builder
	printError(&sanitized, errors.New("bad\x1b\x07\tline\nnext"))
	if got := sanitized.String(); got != "bad linenext\n" {
		t.Errorf("printError = %q; want %q", got, "bad linenext\n")
	}
}

func TestDisplayMessageID(t *testing.T) {
	input := "Message-ID: (comment) <bela@example.org>\nIn-Reply-To: <eva@example.org>\n <kata@example.org>\n\n"
	want := "Message-ID: bela@example.org\nIn-Reply-To: eva@example.org, kata@example.org\n"
	if got := display(t, input, []string{"Message-ID", "In-Reply-To"}, false, false); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
	if got := display(t, "Message-ID:\n\n", []string{"Message-ID"}, false, false); got != "Message-ID: \n" {
		t.Errorf("empty = %q; want %q", got, "Message-ID: \n")
	}
}

func TestPickHeader(t *testing.T) {
	input := "From: =?ISO-8859-2?Q?Kov=E1cs_B=E9la?= <bela@example.org>\n" +
		"Date: Fri, 04 Dec 2026 12:00:00 GMT\n" +
		"Content-Type: text/plain; charset=x-bogus\n" +
		"X-Note: One\n Two\nX-Note: Three\nX/Extra: Four\nX-Empty:\n\nFrom a line in the body.\n"
	for _, tt := range []struct{ header, want string }{
		{"fRoM", "Kovács Béla <bela@example.org>\n"},
		{"Date", "2026-12-04 12:00:00 +0000 GMT\n"},
		{"X-Note", "One Two, Three\n"},
		{"x/extra", "Four\n"},
		{"X-Empty", "\n"},
	} {
		t.Run(tt.header, func(t *testing.T) {
			var out strings.Builder
			if err := pickHeader(&out, io.Discard, strings.NewReader(input), tt.header); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tt.want {
				t.Errorf("output = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestPickHeaderMultipleMessageIDs(t *testing.T) {
	input := "Message-ID: <bela@example.org> <eva@example.org>\nMessage-Id: <kata@example.org>\n\n"
	var out, errOut strings.Builder
	if err := pickHeader(&out, &errOut, strings.NewReader(input), "Message-ID"); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "bela@example.org\n" {
		t.Errorf("output = %q; want the first message ID", got)
	}
	for _, want := range []string{"Message-ID: multiple values", "Message-ID: multiple fields"} {
		if !strings.Contains(errOut.String(), want) {
			t.Errorf("stderr = %q; want %q", errOut.String(), want)
		}
	}
}

func TestPickHeaderErrors(t *testing.T) {
	for _, tt := range []struct{ name, input, header, want string }{
		{"missing header", "Subject: hello\n\n", "From", "missing header"},
		{"mbox", "From bela@example.org Fri Dec  4 12:00:00 2026\nFrom: bela@example.org\n\n", "From", "mbox"},
		{"invalid message", "invalid header\n\n", "From", "malformed"},
		{"invalid message ID", "Message-ID: <bela@example.org> extra\n\n", "Message-ID", "Message-ID:"},
		{"invalid name", "Subject: hello\n\n", "bad name", "invalid header name"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			err := pickHeader(&out, io.Discard, strings.NewReader(tt.input), tt.header)
			if out.Len() != 0 || err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("output = %q, error = %v; want no output and an error containing %q", out.String(), err, tt.want)
			}
		})
	}
}

func TestDisplayAttachments(t *testing.T) {
	input := "Subject: Ebéd\nContent-Type: multipart/mixed; boundary=mixed\n\n" +
		"--mixed\nContent-Type: text/plain\n\nJó étvágyat!\n" +
		"--mixed\nContent-Type: text/html\n\n<p>Jó étvágyat!</p>\n" +
		"--mixed\nContent-Type: image/png\nContent-Disposition: inline; filename=\"logo.png\"\n\npng\n" +
		"--mixed\nContent-Type: application/pdf\nContent-Disposition: attachment; filename=\"=?UTF-8?Q?men=C3=BC=07.pdf?=\"\n\npdf\n" +
		"--mixed\nContent-Type: application/octet-stream\n\nbin\n" +
		"--mixed\nContent-Type: message/rfc822\n\nSubject: Vacsora\nContent-Type: multipart/mixed; boundary=inner\n\n" +
		"--inner\nContent-Type: text/plain\n\nLeves\n" +
		"--inner\nContent-Type: text/plain\nContent-Disposition: attachment; filename=\"recept.txt\"\n\nSó\n--inner--\n" +
		"--mixed--\n"
	want := "Subject:  Ebéd\n\n-----------------------------------------\n\nJó étvágyat!\n\n" +
		"Attachments:\n- menü.pdf (application/pdf)\n- (application/octet-stream)\n- (message/rfc822)\n"
	if got := display(t, input, []string{"Subject"}, true, false); got != want {
		t.Errorf("default = %q; want %q", got, want)
	}
	wantDigest := "Subject:  Ebéd\n\n-----------------------------------------\n\nJó étvágyat!\n" +
		"\n **** message/rfc822 **** \n\nSubject:  Vacsora\n\n-----------------------------------------\n\nLeves\n\n" +
		"Attachments:\n- recept.txt (text/plain)\n\n" +
		"Attachments:\n- menü.pdf (application/pdf)\n- (application/octet-stream)\n"
	if got := display(t, input, []string{"Subject"}, true, true); got != wantDigest {
		t.Errorf("digest = %q; want %q", got, wantDigest)
	}
	if got := display(t, input, []string{"Subject"}, false, false); got != "Subject:  Ebéd\n" {
		t.Errorf("headers only = %q; want headers only", got)
	}
	wantDigestHeaders := "Subject:  Ebéd\n\n **** message/rfc822 **** \n\nSubject:  Vacsora\n"
	if got := display(t, input, []string{"Subject"}, false, true); got != wantDigestHeaders {
		t.Errorf("digest headers only = %q; want %q", got, wantDigestHeaders)
	}
}

func TestDisplayMalformedDigest(t *testing.T) {
	input := "Content-Type: multipart/mixed; boundary=mixed\n\n" +
		"--mixed\nContent-Type: message/rfc822\n\nmalformed header\n\n" +
		"--mixed\nContent-Type: text/plain\n\nEbéd\n--mixed--\n"
	want := "\n-----------------------------------------\n\n\n **** message/rfc822 **** \n\nEbéd\n"
	got, errOut := displayErr(t, input, nil, true, true)
	if got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
	if !strings.Contains(errOut, "malformed") {
		t.Errorf("stderr = %q; want malformed error", errOut)
	}
}

func TestNextPartFallbacks(t *testing.T) {
	input := "Content-Type: multipart/mixed; boundary=mixed\n\n" +
		"--mixed\nContent-Type: text/plain ; bad==param\n\nEbéd\n" +
		"--mixed\nContent-Type: application/pdf; name=\"=?UTF-8?Q?men=C3=BC.pdf?=\"\n\npdf\n" +
		"--mixed\nContent-Type: APPLICATION/OCTET-STREAM ; bad==param\n\nbin\n--mixed--\n"
	want := "\n-----------------------------------------\n\nEbéd\n\n" +
		"Attachments:\n- menü.pdf (application/pdf)\n- (application/octet-stream)\n"
	if got := display(t, input, nil, true, false); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
}

func TestDisplayUnknownCharset(t *testing.T) {
	input := "Subject: =?x-bogus?Q?Eb=E9d?=\nContent-Type: multipart/mixed; boundary=mixed\n\n" +
		"--mixed\nContent-Type: text/html; charset=x-bogus\n\n<p>html</p>\n" +
		"--mixed\nContent-Type: text/plain; charset=x-bogus\n\nLeves\n" +
		"--mixed\nContent-Type: text/plain; charset=UTF-8\n\nDesszert\n" +
		"--mixed\nContent-Type: application/pdf\nContent-Disposition: attachment; filename=\"menü.pdf\"\n\npdf\n--mixed--\n"
	got, errOut := displayErr(t, input, []string{"Subject"}, true, false)
	want := "Subject:  =?x-bogus?Q?Eb=E9d?=\n\n-----------------------------------------\n\nLeves\nDesszert\n\n" +
		"Attachments:\n- menü.pdf (application/pdf)\n"
	if got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
	if !strings.Contains(errOut, "x-bogus") {
		t.Errorf("stderr = %q; want unknown charset warning", errOut)
	}
}
