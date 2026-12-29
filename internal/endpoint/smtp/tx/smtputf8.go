package smtptx

import (
	"context"
	"io"

	"github.com/emersion/go-smtp"
	"github.com/foxcpp/maddy/framework/address"
	"github.com/foxcpp/maddy/framework/exterrors"
)

type smtputf8Tx struct {
	tx   Tx
	opts *smtp.MailOptions

	// Normalized recipient => addresses as sent by the client.
	rcpts map[string][]string
}

func NewSMTPUTF8(tx Tx) Tx {
	return &smtputf8Tx{tx: tx, rcpts: make(map[string][]string)}
}

func (tx *smtputf8Tx) ID() string {
	return tx.tx.ID()
}

func (tx *smtputf8Tx) Mail(ctx context.Context, from string, opts *smtp.MailOptions) error {
	from, err := cleanFrom(from, opts)
	if err != nil {
		return err
	}

	if err := tx.tx.Mail(ctx, from, opts); err != nil {
		return err
	}

	tx.opts = opts
	return nil
}

func (tx *smtputf8Tx) Rcpt(ctx context.Context, to string, opts *smtp.RcptOptions) error {
	cleanRcpt, err := cleanTo(to, tx.opts)
	if err != nil {
		return err
	}

	if err := tx.tx.Rcpt(ctx, cleanRcpt, opts); err != nil {
		return err
	}
	tx.rcpts[cleanRcpt] = append(tx.rcpts[cleanRcpt], to)
	return nil
}

func (tx *smtputf8Tx) Data(ctx context.Context, r io.Reader) error {
	return tx.tx.Data(ctx, r)
}

func (tx *smtputf8Tx) LMTPData(ctx context.Context, r io.Reader, sc smtp.StatusCollector) error {
	return tx.tx.LMTPData(ctx, r, originalRcptStatus{rcpts: tx.rcpts, sc: sc})
}

// originalRcptStatus reports statuses using addresses sent by the client,
// go-smtp panics on any other.
type originalRcptStatus struct {
	rcpts map[string][]string
	sc    smtp.StatusCollector
}

func (s originalRcptStatus) SetStatus(rcptTo string, err error) {
	for _, original := range s.rcpts[rcptTo] {
		s.sc.SetStatus(original, err)
	}
}

func (tx *smtputf8Tx) Close() error {
	return tx.tx.Close()
}

func cleanFrom(from string, opts *smtp.MailOptions) (string, error) {
	// INTERNATIONALIZATION: Do not permit non-ASCII addresses unless SMTPUTF8 is
	// used.
	if !opts.UTF8 {
		for _, ch := range from {
			if ch > 128 {
				return "", &exterrors.SMTPError{
					Code:         550,
					EnhancedCode: exterrors.EnhancedCode{5, 6, 7},
					Message:      "SMTPUTF8 is required for non-ASCII senders",
				}
			}
		}
	}

	// Decode punycode, normalize to NFC and case-fold address.
	cleanFrom := from
	if from != "" {
		var err error
		cleanFrom, err = address.CleanDomain(from)
		if err != nil {
			return "", &exterrors.SMTPError{
				Code:         553,
				EnhancedCode: exterrors.EnhancedCode{5, 1, 7},
				Message:      "Unable to normalize the sender address",
			}
		}
	}

	return cleanFrom, nil
}

func cleanTo(to string, mailOpts *smtp.MailOptions) (string, error) {
	// INTERNATIONALIZATION: Do not permit non-ASCII addresses unless SMTPUTF8 is
	// used.
	if !address.IsASCII(to) && !mailOpts.UTF8 {
		return "", &exterrors.SMTPError{
			Code:         553,
			EnhancedCode: exterrors.EnhancedCode{5, 6, 7},
			Message:      "SMTPUTF8 is required for non-ASCII recipients",
		}
	}
	cleanTo, err := address.CleanDomain(to)
	if err != nil {
		return "", &exterrors.SMTPError{
			Code:         501,
			EnhancedCode: exterrors.EnhancedCode{5, 1, 2},
			Message:      "Unable to normalize the recipient address",
		}
	}
	return cleanTo, nil
}
