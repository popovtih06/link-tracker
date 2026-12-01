package githubrepo

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/valkey-io/valkey-go"
)

const (
	latestCommitTTL = 30 * time.Second
	cacheTimeout    = 500 * time.Millisecond
)

type CommitLookup struct {
	cache valkey.Client
	fetch func(context.Context, string, string) (string, error)
}

func NewCommitLookup(addr string) (*CommitLookup, error) {
	lookup := &CommitLookup{fetch: getLatestCommitSHA}
	if addr == "" {
		return lookup, nil
	}

	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:       []string{addr},
		ForceSingleClient: true,
		DisableCache:      true,
		DisableRetry:      true,
		Dialer:            net.Dialer{Timeout: cacheTimeout},
		ConnWriteTimeout:  cacheTimeout,
	})
	lookup.cache = client
	return lookup, err
}

func (lookup *CommitLookup) Close() {
	if lookup.cache != nil {
		lookup.cache.Close()
	}
}

func (lookup *CommitLookup) Get(ctx context.Context, owner, repo string) (string, error) {
	if lookup.cache == nil {
		return lookup.fetch(ctx, owner, repo)
	}

	key := "linktracker:github:latest-sha:" + strings.ToLower(owner+"/"+repo)
	readCtx, cancelRead := context.WithTimeout(ctx, cacheTimeout)
	sha, err := lookup.cache.Do(readCtx, lookup.cache.B().Get().Key(key).Build()).ToString()
	cancelRead()
	if err == nil && sha != "" {
		return sha, nil
	}

	sha, err = lookup.fetch(ctx, owner, repo)
	if err != nil || sha == "" {
		return sha, err
	}

	writeCtx, cancelWrite := context.WithTimeout(ctx, cacheTimeout)
	defer cancelWrite()
	lookup.cache.Do(writeCtx, lookup.cache.B().Set().Key(key).Value(sha).Ex(latestCommitTTL).Build())
	return sha, nil
}
