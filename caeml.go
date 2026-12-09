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
	"github.com/emersion/go-message"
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

func singleValueHeader(name string) bool {
	switch name {
	case "date", "sender", "message-id", "subject",
		"mime-version", "content-type", "content-transfer-encoding", "content-id", "content-description", "content-disposition",
		"list-id", "list-help", "list-unsubscribe", "list-subscribe", "list-post", "list-owner", "list-archive", "list-unsubscribe-post",
		"auto-submitted", "original-message-id":
		return true
	}
	return false
}

func headerValues(errW io.Writer, h *mail.Header, key string) ([]string, error) {
	fields := h.Fields()
	name := strings.ToLower(key)
	single := singleValueHeader(name)
	onePerField := single || name == "resent-sender" || name == "resent-message-id"
	var values []string
	for fields.Next() {
		if !strings.EqualFold(fields.Key(), key) {
			continue
		}
		if single && values != nil {
			printError(errW, fmt.Errorf("%s: multiple fields; using the first", key))
			break
		}
		if values == nil {
			values = []string{}
		}
		start := len(values)
		value := fields.Value()
		switch name {
		case "from", "to", "cc", "bcc", "sender", "reply-to",
			"resent-from", "resent-sender", "resent-to", "resent-cc", "resent-bcc":
			if value == "" {
				continue
			}
			addresses, err := mail.ParseAddressList(value)
			if err != nil {
				return nil, err
			}
			for _, address := range addresses {
				values = append(values, formatMailbox(address))
			}
		case "date":
			if value == "" {
				values = append(values, "")
				continue
			}
			date, err := netmail.ParseDate(value)
			if err != nil {
				return nil, err
			}
			values = append(values, date.String())
		case "message-id", "content-id", "original-message-id", "resent-message-id", "in-reply-to", "references", "supersedes":
			if value == "" {
				continue
			}
			var field mail.Header
			field.Set(key, value)
			ids, err := field.MsgIDList(key)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				values = append(values, sanitizeHeader(id))
			}
		default:
			text, err := fields.Text()
			if err != nil && !message.IsUnknownCharset(err) {
				return nil, err
			}
			values = append(values, sanitizeHeader(text))
		}
		if onePerField && len(values)-start > 1 {
			printError(errW, fmt.Errorf("%s: multiple values; using the first", key))
			values = values[:start+1]
		}
	}
	return values, nil
}

func parseMail(w, errW io.Writer, r *mail.Reader, headers []string, printBody bool, digestMode bool) {
	for _, header := range headers {
		values, err := headerValues(errW, &r.Header, header)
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
	var attachments []string
	for printBody || digestMode {
		part, err := nextPart(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			printError(errW, err)
			if !message.IsUnknownCharset(err) {
				break
			}
		}
		if printBody && !part.attachment && part.mediaType == "text/plain" {
			text, err := readBody(part.body)
			if err != nil {
				printError(errW, err)
			}
			fmt.Fprintln(w, text)
		} else if digestMode && part.mediaType == "message/rfc822" {
			fmt.Fprint(w, "\n **** message/rfc822 **** \n\n")
			reader, err := mail.CreateReader(part.body)
			if err != nil {
				printError(errW, err)
			}
			if reader != nil {
				parseMail(w, errW, reader, headers, printBody, false)
			}
		} else if printBody && part.attachment {
			if part.filename != "" {
				attachments = append(attachments, fmt.Sprintf("- %s (%s)", part.filename, part.mediaType))
			} else {
				attachments = append(attachments, fmt.Sprintf("- (%s)", part.mediaType))
			}
		}
	}
	if len(attachments) > 0 {
		fmt.Fprintln(w, "\nAttachments:")
		for _, item := range attachments {
			fmt.Fprintln(w, item)
		}
	}
}

type mailPart struct {
	mediaType  string
	attachment bool
	filename   string
	body       io.Reader
}

func nextPart(r *mail.Reader) (mailPart, error) {
	part, partErr := r.NextPart()
	if part == nil {
		return mailPart{}, partErr
	}
	var hdr message.Header
	var attachment bool
	switch h := part.Header.(type) {
	case *mail.AttachmentHeader:
		hdr = h.Header
		attachment = true
	case *mail.InlineHeader:
		hdr = h.Header
	}
	mediaType, params, err := hdr.ContentType()
	if err != nil {
		mediaType, _, _ = strings.Cut(mediaType, ";")
		mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	}
	mediaType = sanitizeHeader(mediaType)
	_, dispParams, _ := hdr.ContentDisposition()
	filename := dispParams["filename"]
	if filename == "" {
		filename = params["name"]
	}
	return mailPart{
		mediaType:  mediaType,
		attachment: attachment,
		filename:   sanitizeHeader(filename),
		body:       part.Body,
	}, partErr
}

func readBody(body io.Reader) (string, error) {
	var buf strings.Builder
	_, err := io.Copy(&buf, body)
	return sanitizeBody(buf.String()), err
}

func pickHeader(w, errW io.Writer, input io.Reader, key string) error {
	if key == "" || strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 || r == ':' }) >= 0 {
		return fmt.Errorf("invalid header name %q", key)
	}
	reader := bufio.NewReader(input)
	if prefix, _ := reader.Peek(len("From ")); string(prefix) == "From " {
		return fmt.Errorf("expected one message, got an mbox stream")
	}
	entity, err := message.Read(reader)
	if err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
		return err
	}
	values, err := headerValues(errW, &mail.Header{Header: entity.Header}, key)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	if values == nil {
		return fmt.Errorf("missing header: %s", key)
	}
	_, err = fmt.Fprintln(w, strings.Join(values, ", "))
	return err
}

func main() {
	args := make([]string, len(os.Args))
	copy(args, os.Args)

	opts, optind, err := getopt.Getopts(args, "H:ODjp:")
	if err != nil {
		printError(os.Stderr, err)
		os.Exit(1)
	}

	headers := []string{"From", "To", "Cc", "Bcc", "Date", "Subject"}
	printBody := true
	digestMode := false
	jsonOutput := false
	var pick bool
	var key string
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
		} else if opt.Option == 'j' {
			jsonOutput = true
		} else if opt.Option == 'p' {
			pick = true
			key = opt.Value
		}
	}
	if pick && len(opts) != 1 {
		printError(os.Stderr, fmt.Errorf("-p cannot be combined with other options"))
		os.Exit(1)
	}

	var input io.Reader = bufio.NewReader(os.Stdin)
	if len(args[optind:]) > 0 {
		path := strings.Join(args[optind:], " ")
		f, err := os.Open(path)
		if err != nil {
			printError(os.Stderr, err)
			os.Exit(1)
		}
		defer f.Close()
		input = f
	}
	if pick {
		if err := pickHeader(os.Stdout, os.Stderr, input, key); err != nil {
			printError(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	r, err := mail.CreateReader(input)
	if err != nil {
		printError(os.Stderr, err)
		if r == nil || !message.IsUnknownCharset(err) {
			os.Exit(1)
		}
	}

	if jsonOutput {
		if err := writeJSON(os.Stdout, os.Stderr, r, headers, printBody, digestMode); err != nil {
			printError(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	parseMail(os.Stdout, os.Stderr, r, headers, printBody, digestMode)
}
