package main

import (
	"strings"
	"testing"

	"github.com/emersion/go-message/mail"
)

func TestWriteJSON(t *testing.T) {
	input := "From: =?ISO-8859-2?Q?Kov=E1cs_B=E9la?= <bela@example.org>\n" +
		"Cc:\nComments: One\nComments: Two\nContent-Type: multipart/mixed; boundary=mixed\n\n" +
		"--mixed\n\nEbéd\n" +
		"--mixed\nContent-Type: text/html\n\n<p>Ebéd</p>\n" +
		"--mixed\nContent-Type: text/plain\nContent-Disposition: attachment; filename=\"jegyzet.txt\"\n\nTitkos\n" +
		"--mixed\nContent-Type: application/pdf\nContent-Disposition: attachment; filename=\"=?UTF-8?Q?men=C3=BC=07.pdf?=\"\n\npdf\n" +
		"--mixed\nContent-Type: message/rfc822\nContent-Disposition: attachment; filename=\"eredeti.eml\"\n\n" +
		"Subject: Vacsora\nContent-Type: multipart/mixed; boundary=inner\n\n" +
		"--inner\n\nJó étvágyat!\n" +
		"--inner\nContent-Type: text/plain\nContent-Disposition: attachment; filename=\"recept.txt\"\n\nSó\n--inner--\n" +
		"--mixed\nContent-Type: image/png\nContent-Disposition: inline; filename=\"logo.png\"\n\npng\n" +
		"--mixed\nContent-Type: text/plain\n\nDesszert\n--mixed--\n"
	selected := `"headers":{"cc":[],"comments":["One","Two"],"from":["Kovács Béla <bela@example.org>"]}`
	prefix := `{"type":"text/plain","disposition":"inline","content":"Ebéd"},` +
		`{"type":"text/html","disposition":"inline"},` +
		`{"type":"text/plain","disposition":"attachment","filename":"jegyzet.txt"},` +
		`{"type":"application/pdf","disposition":"attachment","filename":"menü.pdf"},`
	suffix := `,{"type":"image/png","disposition":"inline","filename":"logo.png"},` +
		`{"type":"text/plain","disposition":"inline","content":"Desszert"}`
	attached := `{"type":"message/rfc822","disposition":"attachment","filename":"eredeti.eml"`
	for _, tt := range []struct {
		name         string
		body, digest bool
		want         string
	}{
		{"body", true, false, `{` + selected + `,"parts":[` + prefix + attached + `}` + suffix + `]}`},
		{"headers only", false, false, `{` + selected + `}`},
		{"digest", true, true, `{` + selected + `,"parts":[` + prefix + attached + `,"message":{"headers":{"subject":"Vacsora"},"parts":[{"type":"text/plain","disposition":"inline","content":"Jó étvágyat!"},{"type":"text/plain","disposition":"attachment","filename":"recept.txt"}]}}` + suffix + `]}`},
		{"digest headers only", false, true, `{` + selected + `,"parts":[` + attached + `,"message":{"headers":{"subject":"Vacsora"}}}]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := mail.CreateReader(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			var out, errOut strings.Builder
			if err := writeJSON(&out, &errOut, r, []string{"Comments", "Subject", "From", "Cc"}, tt.body, tt.digest); err != nil {
				t.Fatal(err)
			}
			if errOut.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errOut.String())
			}
			if got := out.String(); got != tt.want+"\n" {
				t.Errorf("output = %s; want %s", got, tt.want)
			}
		})
	}
	t.Run("empty inline body", func(t *testing.T) {
		r, err := mail.CreateReader(strings.NewReader("Subject: Ebéd\n\n"))
		if err != nil {
			t.Fatal(err)
		}
		var out, errOut strings.Builder
		if err := writeJSON(&out, &errOut, r, []string{"Subject"}, true, false); err != nil {
			t.Fatal(err)
		}
		want := `{"headers":{"subject":"Ebéd"},"parts":[{"type":"text/plain","disposition":"inline","content":""}]}` + "\n"
		if out.String() != want || errOut.Len() != 0 {
			t.Errorf("output = %s, stderr = %q; want %s", out.String(), errOut.String(), want)
		}
	})
}

func TestWriteJSONBestEffort(t *testing.T) {
	for _, tt := range []struct {
		name         string
		input        string
		headers      []string
		body, digest bool
		want         string
		wantErrs     []string
	}{
		{
			name:     "bad selected header",
			input:    "Date: someday\nSubject: Ebéd\n\nJó étvágyat!",
			headers:  []string{"Date", "Subject"},
			body:     true,
			want:     `{"headers":{"subject":"Ebéd"},"parts":[{"type":"text/plain","disposition":"inline","content":"Jó étvágyat!"}]}`,
			wantErrs: []string{"Date:"},
		},
		{
			name: "duplicate singleton values",
			input: "Message-ID: <first@example.org>\nMessage-Id: <second@example.org>\n" +
				"Subject:\nSubject: Second subject\nSender: first@example.org, second@example.org\n" +
				"List-Id: Example <list.example.org>\n\n",
			headers:  []string{"message-id", "Subject", "Sender", "List-ID"},
			want:     `{"headers":{"list-id":"Example <list.example.org>","message-id":"first@example.org","sender":"<first@example.org>","subject":""}}`,
			wantErrs: []string{"message-id: multiple fields", "Subject: multiple fields", "Sender: multiple values"},
		},
		{
			name: "message IDs in other headers",
			input: "Content-ID: <part@example.org>\nOriginal-Message-ID: <original@example.org>\n" +
				"In-Reply-To: <parent@example.org>\nReferences: <root@example.org>\n <parent@example.org>\n" +
				"Resent-Message-ID: <first@example.org> <extra@example.org>\nResent-Message-Id: <second@example.org>\n" +
				"Supersedes: <one@example.org> <two@example.org>\n\n",
			headers: []string{"Content-ID", "Original-Message-ID", "In-Reply-To", "References", "Resent-Message-ID", "Supersedes"},
			want: `{"headers":{"content-id":"part@example.org","in-reply-to":["parent@example.org"],` +
				`"original-message-id":"original@example.org","references":["root@example.org","parent@example.org"],` +
				`"resent-message-id":["first@example.org","second@example.org"],"supersedes":["one@example.org","two@example.org"]}}`,
			wantErrs: []string{"Resent-Message-ID: multiple values"},
		},
		{
			name: "unknown charset part and nested message",
			input: "Content-Type: multipart/mixed; boundary=mixed\n\n" +
				"--mixed\nContent-Type: text/html; charset=x-outer\n\n<p>html</p>\n" +
				"--mixed\nContent-Type: text/plain\n\nEbéd\n" +
				"--mixed\nContent-Type: message/rfc822\n\nSubject: Vacsora\nContent-Type: text/plain; charset=x-nested\n\nLeves\n--mixed--\n",
			headers: []string{"Subject"},
			body:    true,
			digest:  true,
			want: `{"headers":{},"parts":[{"type":"text/html","disposition":"inline"},` +
				`{"type":"text/plain","disposition":"inline","content":"Ebéd"},` +
				`{"type":"message/rfc822","disposition":"attachment","message":{"headers":{"subject":"Vacsora"},"parts":[{"type":"text/plain","disposition":"inline","content":"Leves"}]}}]}`,
			wantErrs: []string{"x-outer", "x-nested"},
		},
		{
			name: "malformed nested message",
			input: "Content-Type: multipart/mixed; boundary=mixed\n\n" +
				"--mixed\nContent-Type: message/rfc822\n\nmalformed header\n\n" +
				"--mixed\nContent-Type: text/plain\n\nEbéd\n--mixed--\n",
			body:     true,
			digest:   true,
			want:     `{"headers":{},"parts":[{"type":"message/rfc822","disposition":"attachment"},{"type":"text/plain","disposition":"inline","content":"Ebéd"}]}`,
			wantErrs: []string{"malformed"},
		},
		{
			name: "missing closing boundary",
			input: "Content-Type: multipart/mixed; boundary=mixed\n\n" +
				"--mixed\nContent-Type: text/plain\n\nEbéd\n",
			body:     true,
			want:     `{"headers":{},"parts":[{"type":"text/plain","disposition":"inline","content":"Ebéd"}]}`,
			wantErrs: []string{"unexpected EOF", "NextPart"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := mail.CreateReader(strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			var out, errOut strings.Builder
			if err := writeJSON(&out, &errOut, r, tt.headers, tt.body, tt.digest); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tt.want+"\n" {
				t.Errorf("output = %s; want %s", got, tt.want)
			}
			for _, wantErr := range tt.wantErrs {
				if !strings.Contains(errOut.String(), wantErr) {
					t.Errorf("stderr = %q; want %q", errOut.String(), wantErr)
				}
			}
		})
	}
}
