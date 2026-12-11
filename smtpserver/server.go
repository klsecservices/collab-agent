package smtpserver

import (
	"io"
	"os"
	"strings"
	"time"

	"collab-agent/models"
	"collab-agent/reqlog"

	"github.com/emersion/go-smtp"
)

var baseDomain = os.Getenv("BASE_DOMAIN")

type Server struct {
	logger *reqlog.Logger
}

func (s *Server) NewSession(c *smtp.Conn) (smtp.Session, error) {
	return &Session{logger: s.logger, remoteAddr: c.Conn().RemoteAddr().String()}, nil
}

type Session struct {
	from       string
	to         string
	data       []byte
	logger     *reqlog.Logger
	remoteAddr string
}

func (s *Session) Reset() {}

func (s *Session) Mail(from string, opts *smtp.MailOptions) error {
	s.from = from
	return nil
}

func (s *Session) Rcpt(to string, opts *smtp.RcptOptions) error {
	s.to = to
	return nil
}

func splitByLastOccurrence(input string, character rune) []string {
	idx := strings.LastIndex(input, string(character))
	if idx < 0 {
		return []string{input}
	}
	return []string{input[:idx], input[idx+1:]}
}

func (s *Session) Data(r io.Reader) error {
	if b, err := io.ReadAll(r); err != nil {
		return err
	} else {
		s.data = b
	}

	if strings.Contains(s.to, "@") {
		parts := splitByLastOccurrence(s.to, '@')
		domain := parts[1]
		if strings.HasSuffix(domain, "."+baseDomain) {
			subdomain := strings.TrimSuffix(domain, "."+baseDomain)
			parts := strings.Split(subdomain, ".")
			host := parts[len(parts)-1] + "." + baseDomain

			var req models.SMTPRequest
			req.From = s.from
			req.To = s.to
			req.Data = s.data
			req.UserIp = s.remoteAddr
			req.Host = host
			req.Timestamp = time.Now()

			s.logger.LogSMTP(req)
		}
	}

	return nil
}

func (s *Session) Logout() error {
	return nil
}

func NewServer(logger *reqlog.Logger) *smtp.Server {
	srv := &Server{logger: logger}
	s := smtp.NewServer(srv)

	s.AllowInsecureAuth = true
	s.WriteTimeout = 10 * time.Second
	s.ReadTimeout = 10 * time.Second
	s.MaxMessageBytes = 1024 * 1024 * 10
	s.MaxRecipients = 100

	return s
}
