package main

import (
	"errors"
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
	input := "Message-ID: (comment) <bela@example.org>\n\n"
	want := "Message-ID: bela@example.org\n"
	if got := display(t, input, []string{"Message-ID"}, false, false); got != want {
		t.Errorf("display = %q; want %q", got, want)
	}
	if got := display(t, "Message-ID:\n\n", []string{"Message-ID"}, false, false); got != "Message-ID: \n" {
		t.Errorf("empty = %q; want %q", got, "Message-ID: \n")
	}
}
