# CAEML

Reads an email file from either STDIN or from a file passed as the first argument, digests it and outputs it to STDOUT in a more human readable format. This means only From, To, Cc, Bcc, Date and Subject headers are kept and these are decoded and of all the parts only text/plain is returned.

# Why?

A modern email will have about 60 lines of headers _before_ the From header and the "interesting" headers will be encoded in a way, that is pretty hard for humans to read. And that's if the email was two lines. If there were also attachments, then good luck finding anything useful quickly.

Of course this is why you use a MUA instead of reading raw emails, but `caeml` was written for two use cases. One, poking around in your maildir folder, when trying to figure out what's going wrong with your syncing and previewing `message/rfc822` attachments in [aerc](aerc-mail.org).

# Installation

```
go install github.com/ferdinandyb/caeml@latest
```

# Usage

- read from STDIN: `cat test.eml | caeml`
- read from file:  `caeml test.eml`
- change order of headers: `caeml -H "Subject,To,From,Message-Id" test.eml`
- print only headers: `caeml -O test.eml`
- also print contents of any `message/rfc822` parts: `caeml -D test.eml` (respects `-O` and `-H` for these as well)
- extract a header from one message: `caeml -p From test.eml`
- print structured JSON: `caeml -j test.eml`

Default header order is: `caeml -H "From,To,Cc,Bcc,Date,Subject"`
Missing headers are omitted. Headers present with an empty value are displayed with no value.
Message IDs in headers such as `Message-ID`, `In-Reply-To`, and `References`
are shown without angle brackets. If a single-value field is repeated or
contains several values, the first is returned and a diagnostic is printed to stderr.
Attachments are listed at the end unless `-O` is set.

`-p` prints the selected header without the field name, using the same format
as `-H`. For example, `-p Message-ID` prints the ID without angle brackets. A
present but empty field prints an empty line. A missing or invalid field,
malformed header block, or mbox input returns a non-zero status and writes only
to stderr. `-p` cannot be combined with other options.

`-j` outputs structured JSON honoring `-H`, `-O`, and `-D`. `headers` uses
lowercase names. Known single-value headers such as `message-id`, `subject`,
`sender`, and `list-id` are strings. Address lists such as `from`, message ID
lists such as `references`, and repeatable or unknown headers are arrays.
`parts` lists all leaf MIME parts in message order with `type`, `disposition`
(`"inline"` or `"attachment"`), and an optional `filename`. Only inline
`text/plain` parts include `content`. With `-D`, `message/rfc822` parts also
include a nested `message` object using the
same structure (one level deep). `-O` omits `parts` (or keeps only
`message/rfc822` parts with their headers when combined with `-D`). Like text
output, `-j` reports header, charset, and part errors to stderr and still emits
valid JSON for the rest of the message.

# Integration

## aerc
```
message/rfc822=caeml | colorize
```

# Contribution

Patches sent in email are also welcome :)
