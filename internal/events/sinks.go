package events

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"

	drv "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

// MongoSink inserts events into a time-series collection (timeField ts, metaField tenant),
// created when it does not exist.
type MongoSink struct {
	coll *drv.Collection
	// Retention is the collection's expireAfterSeconds as found or set; 0 when it has none.
	Retention time.Duration
}

// NewMongoSink returns the sink of a collection, creating it as a time-series collection whose
// events expire after retention (none when retention is 0). An existing collection is used as it
// is: changing its retention needs collMod, which a readWrite user cannot run, so the sink only
// reads it.
func NewMongoSink(ctx context.Context, db *drv.Database, collection string, retention time.Duration) (*MongoSink, error) {
	ts := options.TimeSeries().SetTimeField("ts").SetMetaField("tenant").SetGranularity("seconds")
	create := options.CreateCollection().SetTimeSeriesOptions(ts)
	if retention > 0 {
		create.SetExpireAfterSeconds(int64(retention / time.Second))
	}
	err := db.CreateCollection(ctx, collection, create)
	var cmdErr drv.CommandError
	if err == nil {
		return &MongoSink{coll: db.Collection(collection), Retention: retention}, nil
	}
	if !(errors.As(err, &cmdErr) && cmdErr.Code == 48) { // 48: NamespaceExists
		return nil, err
	}
	s := &MongoSink{coll: db.Collection(collection)}
	specs, err := db.ListCollectionSpecifications(ctx, bson.D{{Key: "name", Value: collection}})
	if err != nil {
		return nil, err
	}
	if len(specs) == 1 && specs[0].Options != nil {
		if v, err := specs[0].Options.LookupErr("expireAfterSeconds"); err == nil {
			if n, ok := v.AsInt64OK(); ok && n > 0 {
				s.Retention = time.Duration(n) * time.Second
			}
		}
	}
	return s, nil
}

func (s *MongoSink) Write(ctx context.Context, batch []*Event) error {
	docs := make([]interface{}, len(batch))
	for i, ev := range batch {
		docs[i] = ev
	}
	_, err := s.coll.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
	return err
}

// LogSink writes each event to the gateway log, for debugging.
type LogSink struct {
	Logger *zap.Logger
}

func (s LogSink) Write(_ context.Context, batch []*Event) error {
	for _, ev := range batch {
		s.Logger.Info("call event", zap.Any("event", ev))
	}
	return nil
}
