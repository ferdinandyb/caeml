package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"git.sr.ht/~sircmpwn/getopt"
	_ "github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
)

func sanitizeHeader(value string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
}

const rfc5322Specials = `()<>[]:;@\,."`

var escapeDisplayName = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func formatMailbox(address *mail.Address) string {
	mailbox := (&mail.Address{Address: sanitizeHeader(address.Address)}).String()
	name := sanitizeHeader(address.Name)
	if name == "" {
		return mailbox
	}
	if strings.ContainsAny(name, rfc5322Specials) {
		name = `"` + escapeDisplayName.Replace(name) + `"`
	}
	return name + " " + mailbox
}

func parseMail(w io.Writer, r *mail.Reader, headers []string, printBody bool, digestMode bool) {
	h := &mail.Header{Header: r.Header.Header}

	for _, header := range headers {
		switch strings.ToLower(header) {
		case "from", "to", "cc", "bcc":
			addrlist := []string{}
			headerContent, err := h.AddressList(header)
			if err != nil {
				continue
			}
			for _, address := range headerContent {
				addrlist = append(addrlist, formatMailbox(address))
			}
			if len(addrlist) > 0 {
				fmt.Fprint(w, header, ": ")
				for i := 0; i < len(addrlist); i++ {
					if i == len(addrlist)-1 {
						fmt.Fprint(w, addrlist[i], "\n")
					} else {
						fmt.Fprint(w, addrlist[i], ", ")
					}
				}
			}
		case "date":
			time, err := h.Date()
			if err == nil {
				fmt.Fprintln(w, "Date: ", time)
			}
		case "subject":
			subject, err := h.Subject()
			if err == nil {
				fmt.Fprintln(w, "Subject: ", sanitizeHeader(subject))
			}
		default:
			text, err := h.Text(header)
			if err != nil {
				fmt.Fprintln(w, err)
				continue
			}
			fmt.Fprint(w, header, ": ", sanitizeHeader(text), "\n")
		}
	}
	if printBody {
		fmt.Fprint(w, "\n-----------------------------------------\n\n")
	}
	for true {
		part, err := r.NextPart()
		if err != nil {
			break
		}
		contenttype := part.Header.Get("Content-Type")
		contenttypestr := strings.ToLower(strings.Split(contenttype, ";")[0])
		if printBody && contenttypestr == "text/plain" {
			buf := new(strings.Builder)
			_, err := io.Copy(buf, part.Body)
			if err != nil {
				fmt.Fprintln(w, err)
			}
			fmt.Fprintln(w, buf.String())
		} else if digestMode && contenttypestr == "message/rfc822" {
			fmt.Fprint(w, "\n **** message/rfc822 **** \n\n")
			reader, err := mail.CreateReader(part.Body)
			if err != nil {
				fmt.Fprintln(w, err)
			}
			parseMail(w, reader, headers, printBody, false)
		}
	}
}

func main() {
	var r *mail.Reader

	args := make([]string, len(os.Args))
	copy(args, os.Args)

	opts, optind, err := getopt.Getopts(args, "H:OD")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	headers := []string{"From", "To", "Cc", "Bcc", "Date", "Subject"}
	printBody := true
	digestMode := false
	for _, opt := range opts {
		if opt.Option == 'H' {
			headers = strings.Split(opt.Value, ",")
			for i := range headers {
				headers[i] = strings.TrimSpace(headers[i])
			}
		} else if opt.Option == 'O' {
			printBody = false
		} else if opt.Option == 'D' {
			digestMode = true
		}
	}

	if len(args[optind:]) > 0 {
		path := strings.Join(args[optind:], " ")
		f, err := os.Open(path)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		var readerr error
		r, readerr = mail.CreateReader(f)
		if readerr != nil {
			fmt.Println(readerr)
			f.Close()
			os.Exit(1)
		}
	} else {

		var readerr error
		reader := bufio.NewReader(os.Stdin)
		r, readerr = mail.CreateReader(reader)
		if readerr != nil {
			fmt.Println(readerr)
			os.Exit(1)
		}
	}

	parseMail(os.Stdout, r, headers, printBody, digestMode)
}
