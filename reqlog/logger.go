package reqlog

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"collab-agent/models"
	"collab-agent/mongodb"
)

const (
	httpBufSize  = 4096
	dnsBufSize   = 8192
	smtpBufSize  = 1024
	batchSize    = 64
	flushEvery   = 100 * time.Millisecond
	writeTimeout = 10 * time.Second
)

type Logger struct {
	client *mongo.Client
	httpCh chan models.Request
	dnsCh  chan models.DNSRequest
	smtpCh chan models.SMTPRequest
}

func New(client *mongo.Client) *Logger {
	l := &Logger{
		client: client,
		httpCh: make(chan models.Request, httpBufSize),
		dnsCh:  make(chan models.DNSRequest, dnsBufSize),
		smtpCh: make(chan models.SMTPRequest, smtpBufSize),
	}
	go l.runHTTP()
	go l.runDNS()
	go l.runSMTP()
	return l
}

func (l *Logger) LogHTTP(req models.Request) {
	select {
	case l.httpCh <- req:
	default:
		fmt.Println("HTTP request log buffer full, dropping")
	}
}

func (l *Logger) LogDNS(req models.DNSRequest) {
	select {
	case l.dnsCh <- req:
	default:
		fmt.Println("DNS request log buffer full, dropping")
	}
}

func (l *Logger) LogSMTP(req models.SMTPRequest) {
	select {
	case l.smtpCh <- req:
	default:
		fmt.Println("SMTP request log buffer full, dropping")
	}
}

func (l *Logger) runHTTP() {
	ticker := time.NewTicker(flushEvery)
	defer ticker.Stop()
	batch := make([]models.Request, 0, batchSize)
	for {
		select {
		case req := <-l.httpCh:
			batch = append(batch, req)
			if len(batch) >= batchSize {
				l.flushHTTP(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				l.flushHTTP(batch)
				batch = batch[:0]
			}
		}
	}
}

func (l *Logger) runDNS() {
	ticker := time.NewTicker(flushEvery)
	defer ticker.Stop()
	batch := make([]models.DNSRequest, 0, batchSize)
	for {
		select {
		case req := <-l.dnsCh:
			batch = append(batch, req)
			if len(batch) >= batchSize {
				l.flushDNS(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				l.flushDNS(batch)
				batch = batch[:0]
			}
		}
	}
}

func (l *Logger) runSMTP() {
	ticker := time.NewTicker(flushEvery)
	defer ticker.Stop()
	batch := make([]models.SMTPRequest, 0, batchSize)
	for {
		select {
		case req := <-l.smtpCh:
			batch = append(batch, req)
			if len(batch) >= batchSize {
				l.flushSMTP(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				l.flushSMTP(batch)
				batch = batch[:0]
			}
		}
	}
}

func (l *Logger) flushHTTP(batch []models.Request) {
	docs := make([]interface{}, len(batch))
	counts := map[string]int64{}
	for i, req := range batch {
		docs[i] = req
		counts[req.Host]++
	}
	if l.insertMany("requests", docs) {
		l.incCounts("requestCountHttp", counts)
	}
}

func (l *Logger) flushDNS(batch []models.DNSRequest) {
	docs := make([]interface{}, len(batch))
	counts := map[string]int64{}
	for i, req := range batch {
		docs[i] = req
		counts[req.Host]++
	}
	if l.insertMany("dns_requests", docs) {
		l.incCounts("requestCountDns", counts)
	}
}

func (l *Logger) flushSMTP(batch []models.SMTPRequest) {
	docs := make([]interface{}, len(batch))
	counts := map[string]int64{}
	for i, req := range batch {
		docs[i] = req
		counts[req.Host]++
	}
	if l.insertMany("smtp_requests", docs) {
		l.incCounts("requestCountSmtp", counts)
	}
}

func (l *Logger) insertMany(collection string, docs []interface{}) bool {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	opts := options.InsertMany().SetOrdered(false)
	_, err := l.client.Database("collab2").Collection(collection).InsertMany(ctx, docs, opts)
	if err != nil {
		mongodb.HandleMongoError(err, l.client)
		return false
	}
	return true
}

func (l *Logger) incCounts(field string, counts map[string]int64) {
	coll := l.client.Database("collab2").Collection("domains")
	for host, n := range counts {
		ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
		_, err := coll.UpdateOne(ctx, bson.M{"host": host}, bson.M{"$inc": bson.M{field: n}})
		cancel()
		if err != nil {
			mongodb.HandleMongoError(err, l.client)
		}
	}
}
