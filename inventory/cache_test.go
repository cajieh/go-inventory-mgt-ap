package inventory

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestCacheKeys(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(listSQL+" LIMIT $1 OFFSET $2").WithArgs(1, 2).
		WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	mock.ExpectQuery(listSQL+" LIMIT $1 OFFSET $2").WithArgs(1, 3).WillReturnRows(rows())
	mock.ExpectQuery(getSQL).WithArgs(itemID).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))

	for _, tc := range []struct{ path, cache, json string }{
		{collectionPath + "?limit=1&offset=2", "MISS", "[" + itemJSON + "]"},
		{collectionPath + "?offset=2&limit=1", "HIT", "[" + itemJSON + "]"},
		{collectionPath + "?limit=1&offset=3", "MISS", "[]"},
		{itemPath, "MISS", itemJSON},
		{itemPath, "HIT", itemJSON},
	} {
		res := response(t, router, "GET", tc.path, "", 200)
		require.Equal(t, tc.cache, res.Header().Get("X-Cache"))
		require.JSONEq(t, tc.json, res.Body.String())
	}
}

func TestCreateInvalidatesList(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(listSQL).WillReturnRows(rows())
	require.JSONEq(t, "[]", request(t, router, "GET", collectionPath, "", 200))
	mock.ExpectBegin()
	mock.ExpectQuery(createSQL).WithArgs(generatedUUID{}, "Laptop", 10, 999.99).
		WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	mock.ExpectCommit()
	request(t, router, "POST", collectionPath, body, 201)
	mock.ExpectQuery(listSQL).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, "["+itemJSON+"]", request(t, router, "GET", collectionPath, "", 200))
}

func TestUpdateAndDeleteInvalidateItem(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(getSQL).WithArgs(itemID).WillReturnRows(rows().AddRow(itemID, "Laptop", 1, 1))
	request(t, router, "GET", itemPath, "", 200)
	mock.ExpectBegin()
	mock.ExpectQuery(updateSQL).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	mock.ExpectCommit()
	request(t, router, "PUT", itemPath, body, 200)
	mock.ExpectQuery(getSQL).WithArgs(itemID).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, itemJSON, request(t, router, "GET", itemPath, "", 200))

	mock.ExpectBegin()
	mock.ExpectExec(deleteSQL).WithArgs(itemID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	request(t, router, "DELETE", itemPath, "", 200)
	mock.ExpectQuery(getSQL).WithArgs(itemID).WillReturnRows(rows())
	request(t, router, "GET", itemPath, "", 404)
}

func TestErrorsAreNotCached(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(getSQL).WillReturnError(errors.New("database unavailable"))
	mock.ExpectQuery(getSQL).WillReturnRows(rows())
	mock.ExpectQuery(getSQL).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	for _, status := range []int{500, 404, 200} {
		request(t, router, "GET", itemPath, "", status)
	}
}

func TestCacheExpiryAndInvalidation(t *testing.T) {
	now := time.Now()
	cache := newReadCache(func() time.Time { return now })
	_, generation := cache.get(itemID)
	cache.put(itemID, []byte(itemJSON), generation)
	now = now.Add(cacheTTL)
	data, generation := cache.get(itemID)
	require.Nil(t, data)

	// A read started before the write should not repopulate the cache.
	cache.invalidate()
	cache.put(itemID, []byte(itemJSON), generation)
	data, _ = cache.get(itemID)
	require.Nil(t, data)
}

func TestCacheBounds(t *testing.T) {
	now := time.Now()
	cache := newReadCache(func() time.Time { return now })
	cache.put("large", make([]byte, maxEntryBytes+1), 0)
	require.Empty(t, cache.entries)
	for i := range maxCacheEntries + 1 {
		now = now.Add(time.Millisecond)
		cache.put(strconv.Itoa(i), []byte("[]"), 0)
	}
	require.Len(t, cache.entries, maxCacheEntries)
	require.NotContains(t, cache.entries, "0")
}
