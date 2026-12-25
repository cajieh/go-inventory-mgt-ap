package inventory

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	itemID         = "9f37f2f4-62ee-4949-a560-3a28d39c90b1"
	collectionPath = "/api/v1/inventory"
	itemPath       = collectionPath + "/" + itemID
	body           = `{"name":"Laptop","stock":10,"price":999.99}`
	itemJSON       = `{"id":"` + itemID + `","name":"Laptop","stock":10,"price":999.99}`

	listSQL   = `SELECT * FROM "items" ORDER BY "id"`
	getSQL    = `SELECT * FROM "items" WHERE id = $1`
	createSQL = `INSERT INTO "items" ("id","name","stock","price") VALUES ($1,$2,$3,$4) RETURNING *`
	updateSQL = `UPDATE "items" SET "name"=$1,"stock"=$2,"price"=$3 WHERE "id" = $4 RETURNING *`
	deleteSQL = `DELETE FROM "items" WHERE id = $1`
)

func setup(t *testing.T) (*gin.Engine, sqlmock.Sqlmock) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	conn, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	require.NoError(t, err)
	t.Cleanup(func() {
		defer conn.Close()
		require.NoError(t, mock.ExpectationsWereMet())
	})
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	return NewRouter(db), mock
}

func request(t *testing.T, router http.Handler, method, path, payload string, status int) string {
	t.Helper()
	return response(t, router, method, path, payload, status).Body.String()
}

func response(t *testing.T, router http.Handler, method, path, payload string, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	require.Equal(t, status, res.Code, res.Body.String())
	require.Equal(t, "application/json; charset=utf-8", res.Header().Get("Content-Type"))
	require.True(t, json.Valid(res.Body.Bytes()), res.Body.String())
	if status != http.StatusCreated {
		require.Empty(t, res.Header().Get("Location"))
	}
	return res
}

func rows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "name", "stock", "price"})
}

func TestEmptyList(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(listSQL).WillReturnRows(rows())
	require.JSONEq(t, "[]", request(t, router, "GET", collectionPath, "", 200))
}

func TestListAndGet(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(listSQL).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, "["+itemJSON+"]", request(t, router, "GET", collectionPath, "", 200))

	mock.ExpectQuery(getSQL).WithArgs(itemID).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, itemJSON, request(t, router, "GET", itemPath, "", 200))
}

func TestUnprefixedCRUD(t *testing.T) {
	router, mock := setup(t)
	const collection = "/inventory"
	const item = collection + "/" + itemID

	mock.ExpectBegin()
	mock.ExpectQuery(createSQL).WithArgs(generatedUUID{}, "Laptop", 10, 999.99).
		WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	mock.ExpectCommit()
	created := response(t, router, "POST", collection, body, 201)
	require.Equal(t, item, created.Header().Get("Location"))

	mock.ExpectQuery(listSQL).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, "["+itemJSON+"]", request(t, router, "GET", collection, "", 200))

	mock.ExpectQuery(getSQL).WithArgs(itemID).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, itemJSON, request(t, router, "GET", item, "", 200))

	mock.ExpectBegin()
	mock.ExpectQuery(updateSQL).WithArgs("Laptop", 10, 999.99, itemID).
		WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	mock.ExpectCommit()
	require.JSONEq(t, itemJSON, request(t, router, "PUT", item, body, 200))

	mock.ExpectBegin()
	mock.ExpectExec(deleteSQL).WithArgs(itemID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.JSONEq(t, `{"message":"Item deleted"}`, request(t, router, "DELETE", item, "", 200))
}

func TestNullCharacterInName(t *testing.T) {
	router, _ := setup(t)
	const invalidBody = `{"name":"Laptop\u0000Pro","stock":5,"price":10}`
	const problem = `{"code":400,"error":"Name cannot contain null characters"}`
	require.JSONEq(t, problem, request(t, router, "POST", collectionPath, invalidBody, 400))
	require.JSONEq(t, problem, request(t, router, "PUT", itemPath, invalidBody, 400))
	require.JSONEq(t, problem, request(t, router, "GET", collectionPath+"?name=Laptop%00Pro", "", 400))
}

func TestListFilters(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(`SELECT * FROM "items" WHERE stock >= $1 ORDER BY "id"`).
		WithArgs(0).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, "["+itemJSON+"]", request(t, router, "GET", collectionPath+"?min_stock=0", "", 200))

	mock.ExpectQuery(`SELECT * FROM "items" WHERE strpos(lower(name), lower($1)) > 0 ORDER BY "id"`).
		WithArgs("50%_off").WillReturnRows(rows())
	require.JSONEq(t, "[]", request(t, router, "GET", collectionPath+"?name=50%25_off", "", 200))
}

func TestListSorting(t *testing.T) {
	router, mock := setup(t)
	for _, tc := range []struct{ query, order string }{
		{"sort_by=name", `"name",id ASC`},
		{"sort_by=stock&order=DESC", `"stock" DESC,id ASC`},
		{"sort_by=price&order=asc", `"price",id ASC`},
		{"order=desc", `"id" DESC`},
	} {
		t.Run(tc.query, func(t *testing.T) {
			mock.ExpectQuery(`SELECT * FROM "items" ORDER BY ` + tc.order).WillReturnRows(rows())
			require.JSONEq(t, "[]", request(t, router, "GET", collectionPath+"?"+tc.query, "", 200))
		})
	}
}

func TestFilteredSortedPage(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(`SELECT * FROM "items" WHERE stock >= $1 AND strpos(lower(name), lower($2)) > 0
		ORDER BY "price" DESC,id ASC LIMIT $3 OFFSET $4`).
		WithArgs(10, "LAP", 5, 2).WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	path := collectionPath + "?name=LAP&min_stock=10&sort_by=price&order=desc&limit=5&offset=2"
	require.JSONEq(t, "["+itemJSON+"]", request(t, router, "GET", path, "", 200))
}

func TestListPagination(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(listSQL + " LIMIT $1").WithArgs(1).
		WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, "["+itemJSON+"]", request(t, router, "GET", collectionPath+"?limit=1", "", 200))

	mock.ExpectQuery(listSQL + " LIMIT $1").WithArgs(5).WillReturnRows(rows())
	require.JSONEq(t, "[]", request(t, router, "GET", collectionPath+"?limit=5&offset=0", "", 200))

	mock.ExpectQuery(listSQL+" LIMIT $1 OFFSET $2").WithArgs(5, 10).
		WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
	require.JSONEq(t, "["+itemJSON+"]", request(t, router, "GET", collectionPath+"?limit=5&offset=10", "", 200))

	mock.ExpectQuery(listSQL + " OFFSET $1").WithArgs(100).WillReturnRows(rows())
	require.JSONEq(t, "[]", request(t, router, "GET", collectionPath+"?offset=100", "", 200))
}

func TestInvalidListParameters(t *testing.T) {
	for _, tc := range []struct {
		queries []string
		message string
	}{
		{[]string{"min_stock=", "min_stock=-1", "min_stock=1.5", "min_stock=abc"}, "min_stock must be a nonnegative integer"},
		{[]string{"sort_by=unknown", "sort_by=price+desc", "sort_by="}, "sort_by must be id, name, stock, or price"},
		{[]string{"sort_by=name&order=sideways"}, "order must be asc or desc"},
		{[]string{"limit=", "limit=0", "limit=-1", "limit=1.5", "limit=abc", "limit=99999999999999999999"}, "limit must be a positive integer"},
		{[]string{"offset=", "offset=-1", "offset=abc", "limit=5&offset=1.5"}, "offset must be a nonnegative integer"},
	} {
		for _, query := range tc.queries {
			t.Run(query, func(t *testing.T) {
				router, _ := setup(t)
				got := request(t, router, "GET", collectionPath+"?"+query, "", 400)
				require.JSONEq(t, `{"code":400,"error":"`+tc.message+`"}`, got)
			})
		}
	}
}

// Check the ID sent to PostgreSQL independently of the mocked RETURNING row.
type generatedUUID struct {
	clientID string
}

func (expected generatedUUID) Match(value driver.Value) bool {
	s, ok := value.(string)
	id, err := uuid.Parse(s)
	return ok && err == nil && id.Version() == 4 && s != expected.clientID
}

func TestCreate(t *testing.T) {
	router, mock := setup(t)
	clientID := uuid.NewString()
	for _, payload := range []string{body, strings.Replace(itemJSON, itemID, clientID, 1)} {
		mock.ExpectBegin()
		mock.ExpectQuery(createSQL).WithArgs(generatedUUID{clientID}, "Laptop", 10, 999.99).
			WillReturnRows(rows().AddRow(itemID, "Laptop", 10, 999.99))
		mock.ExpectCommit()
		res := response(t, router, "POST", collectionPath, payload, http.StatusCreated)
		require.Equal(t, itemPath, res.Header().Get("Location"))
		require.JSONEq(t, `{"status":"CREATED","id":"`+itemID+`","name":"Laptop","stock":10,"price":999.99}`, res.Body.String())
	}
}

func TestUpdateWithZeros(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectBegin()
	mock.ExpectQuery(updateSQL).WithArgs("Sample", 0, 0.0, itemID).
		WillReturnRows(rows().AddRow(itemID, "Sample", 0, 0.0))
	mock.ExpectCommit()
	got := request(t, router, "PUT", itemPath, `{"name":"Sample","stock":0,"price":0}`, 200)
	require.JSONEq(t, `{"id":"`+itemID+`","name":"Sample","stock":0,"price":0}`, got)
}

func TestDelete(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectBegin()
	mock.ExpectExec(deleteSQL).WithArgs(itemID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.JSONEq(t, `{"message":"Item deleted"}`, request(t, router, "DELETE", itemPath, "", 200))
}

func TestItemNotFound(t *testing.T) {
	router, mock := setup(t)
	mock.ExpectQuery(getSQL).WithArgs(itemID).WillReturnRows(rows())
	mock.ExpectBegin()
	mock.ExpectQuery(updateSQL).WithArgs("Laptop", 10, 999.99, itemID).WillReturnRows(rows())
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(deleteSQL).WithArgs(itemID).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		require.JSONEq(t, `{"code":404,"error":"Item not found"}`, request(t, router, method, itemPath, body, 404))
	}
}

func TestInvalidID(t *testing.T) {
	router, _ := setup(t)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		got := request(t, router, method, collectionPath+"/not-a-uuid", body, 400)
		require.JSONEq(t, `{"code":400,"error":"Invalid item ID"}`, got)
	}
}

func TestInvalidBody(t *testing.T) {
	for name, payload := range map[string]string{
		"empty":            "",
		"malformed":        "{",
		"multiple objects": body + body,
		"missing name":     `{"stock":1,"price":1}`,
		"blank name":       `{"name":"  ","stock":1,"price":1}`,
		"missing stock":    `{"name":"A","price":1}`,
		"missing price":    `{"name":"A","stock":1}`,
		"null stock":       `{"name":"A","stock":null,"price":1}`,
		"negative stock":   `{"name":"A","stock":-1,"price":1}`,
		"fractional stock": `{"name":"A","stock":1.5,"price":1}`,
		"negative price":   `{"name":"A","stock":1,"price":-1}`,
		"price overflow":   `{"name":"A","stock":1,"price":10000000000}`,
	} {
		t.Run(name, func(t *testing.T) {
			router, _ := setup(t)
			for method, path := range map[string]string{"POST": collectionPath, "PUT": itemPath} {
				got := request(t, router, method, path, payload, 400)
				var problem errorResponse
				require.NoError(t, json.Unmarshal([]byte(got), &problem))
				require.Equal(t, http.StatusBadRequest, problem.Code)
				require.NotEmpty(t, problem.Error)
			}
		})
	}
}

func TestDatabaseErrors(t *testing.T) {
	router, mock := setup(t)
	failure := errors.New("private database details")
	mock.ExpectQuery(listSQL).WillReturnError(failure)
	mock.ExpectQuery(getSQL).WillReturnError(failure)
	for _, query := range []string{createSQL, updateSQL} {
		mock.ExpectBegin()
		mock.ExpectQuery(query).WillReturnError(failure)
		mock.ExpectRollback()
	}
	mock.ExpectBegin()
	mock.ExpectExec(deleteSQL).WillReturnError(failure)
	mock.ExpectRollback()
	for _, endpoint := range []struct{ method, path string }{
		{"GET", collectionPath}, {"GET", itemPath}, {"POST", collectionPath},
		{"PUT", itemPath}, {"DELETE", itemPath},
	} {
		got := request(t, router, endpoint.method, endpoint.path, body, 500)
		require.JSONEq(t, `{"code":500,"error":"Internal server error"}`, got)
	}
}

func TestRouterErrors(t *testing.T) {
	router, _ := setup(t)
	router.GET("/panic", func(*gin.Context) { panic("private details") })
	for _, path := range []string{"/api/v1/missing", "/missing", "/inventory/extra/path"} {
		require.JSONEq(t, `{"code":404,"error":"Route not found"}`, request(t, router, "GET", path, "", 404))
	}
	require.JSONEq(t, `{"code":405,"error":"Method not allowed"}`, request(t, router, "PATCH", itemPath, "", 405))
	require.JSONEq(t, `{"code":500,"error":"Internal server error"}`, request(t, router, "GET", "/panic", "", 500))
}
