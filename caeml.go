package main

import (
	"bufio"
	"fmt"
	"io"
	netmail "net/mail"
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

func sanitizeBody(body string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, body)
}

func printError(w io.Writer, err error) {
	fmt.Fprintln(w, sanitizeHeader(err.Error()))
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

func headerValues(h *mail.Header, key string) ([]string, error) {
	fields := h.FieldsByKey(key)
	if fields.Len() == 0 {
		return nil, nil
	}
	name := strings.ToLower(key)
	values := []string{}
	for fields.Next() {
		switch name {
		case "from", "to", "cc", "bcc", "sender", "reply-to",
			"resent-from", "resent-sender", "resent-to", "resent-cc", "resent-bcc":
			if fields.Value() == "" {
				continue
			}
			addresses, err := mail.ParseAddressList(fields.Value())
			if err != nil {
				return nil, err
			}
			for _, address := range addresses {
				values = append(values, formatMailbox(address))
			}
		case "date":
			if fields.Value() == "" {
				values = append(values, "")
				continue
			}
			date, err := netmail.ParseDate(fields.Value())
			if err != nil {
				return nil, err
			}
			values = append(values, date.String())
		case "message-id":
			value := fields.Value()
			if value == "" {
				values = append(values, "")
				continue
			}
			var field mail.Header
			field.Set(key, value)
			ids, err := field.MsgIDList(key)
			if err != nil {
				return nil, err
			}
			if len(ids) != 1 {
				return nil, fmt.Errorf("expected one message ID")
			}
			values = append(values, sanitizeHeader(ids[0]))
		default:
			text, err := fields.Text()
			if err != nil {
				return nil, err
			}
			values = append(values, sanitizeHeader(text))
		}
	}
	return values, nil
}

func parseMail(w, errW io.Writer, r *mail.Reader, headers []string, printBody bool, digestMode bool) {
	for _, header := range headers {
		values, err := headerValues(&r.Header, header)
		if err != nil {
			printError(errW, fmt.Errorf("%s: %w", header, err))
			continue
		}
		if values == nil {
			continue
		}
		value := strings.Join(values, ", ")
		switch strings.ToLower(header) {
		case "date":
			fmt.Fprintln(w, "Date: ", value)
		case "subject":
			fmt.Fprintln(w, "Subject: ", value)
		default:
			fmt.Fprint(w, header, ": ", value, "\n")
		}
	}
	if printBody {
		fmt.Fprint(w, "\n-----------------------------------------\n\n")
	}
	for true {
		part, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			printError(errW, err)
			break
		}
		contenttype := part.Header.Get("Content-Type")
		contenttypestr := strings.ToLower(strings.Split(contenttype, ";")[0])
		if printBody && contenttypestr == "text/plain" {
			buf := new(strings.Builder)
			_, err := io.Copy(buf, part.Body)
			if err != nil {
				printError(errW, err)
			}
			fmt.Fprintln(w, sanitizeBody(buf.String()))
		} else if digestMode && contenttypestr == "message/rfc822" {
			fmt.Fprint(w, "\n **** message/rfc822 **** \n\n")
			reader, err := mail.CreateReader(part.Body)
			if err != nil {
				printError(errW, err)
			}
			parseMail(w, errW, reader, headers, printBody, false)
		}
	}
}

func main() {
	var r *mail.Reader

	args := make([]string, len(os.Args))
	copy(args, os.Args)

	opts, optind, err := getopt.Getopts(args, "H:OD")
	if err != nil {
		printError(os.Stderr, err)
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
			printError(os.Stderr, err)
			os.Exit(1)
		}
		var readerr error
		r, readerr = mail.CreateReader(f)
		if readerr != nil {
			printError(os.Stderr, readerr)
			f.Close()
			os.Exit(1)
		}
	} else {

		var readerr error
		reader := bufio.NewReader(os.Stdin)
		r, readerr = mail.CreateReader(reader)
		if readerr != nil {
			printError(os.Stderr, readerr)
			os.Exit(1)
		}
	}

	parseMail(os.Stdout, os.Stderr, r, headers, printBody, digestMode)
}
