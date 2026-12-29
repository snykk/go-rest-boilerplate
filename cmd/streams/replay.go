package main

import (
	"context"
	"fmt"
	"maps"
	"slices"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// replayDead moves the entry entryID of the dead letter stream of the stream name back to name as the original
// entry, with the fields stream.OriginalFields gives (event_id, type, payload, at and traceparent for an event) and
// none of those the dead letter added, and deletes it from the dead letter stream, in one transaction; it returns
// the new entry's ID. It fails naming entryID, and changes nothing, when the dead letter stream holds no entry with
// exactly that ID, or when entryID is not a stream ID.
func replayDead(ctx context.Context, client *goredis.Client, name, entryID string) (string, error) {
	dead := stream.DeadLetter(name)
	entries, err := client.XRangeN(ctx, dead, entryID, entryID, 1).Result()
	if err != nil {
		return "", fmt.Errorf("read entry %s of %s: %w", entryID, dead, err)
	}
	if len(entries) == 0 || entries[0].ID != entryID {
		return "", fmt.Errorf("no entry %s in %s", entryID, dead)
	}

	var added *goredis.StringCmd
	if _, err := client.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		added = pipe.XAdd(ctx, &goredis.XAddArgs{
			Stream: name,
			Values: sorted(stream.OriginalFields(entries[0])),
		})
		pipe.XDel(ctx, dead, entryID)
		return nil
	}); err != nil {
		return "", fmt.Errorf("move entry %s of %s to %s: %w", entryID, dead, name, err)
	}
	return added.Val(), nil
}

// sorted returns fields as a list of names and values, sorted by name.
func sorted(fields map[string]any) []any {
	list := make([]any, 0, 2*len(fields))
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		list = append(list, key, fields[key])
	}
	return list
}
