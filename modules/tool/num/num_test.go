package num

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pkgmysql "vben/pkg/mysql"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) sqlmock.Sqlmock {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	dialector := gormmysql.New(gormmysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	})
	gormDB, err := gorm.Open(dialector, &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open gorm db: %v", err)
	}
	pkgmysql.SetTestDB(gormDB)
	return mock
}

func setupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	Init(r)
	return r
}

// --------------- Model tests ---------------

func TestToolNumTableName(t *testing.T) {
	m := ToolNum{}
	if m.TableName() != "tool_num" {
		t.Errorf("expected table name 'tool_num', got '%s'", m.TableName())
	}
}

func TestToolNumJSONFields(t *testing.T) {
	m := ToolNum{
		Id:    "1",
		Name:  "order-num",
		Label: "Order",
		Numod: "date",
		Nupre: "ORD",
		Nunex: "001",
		Nulen: 5,
		Notes: "order number generator",
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("json marshal failed: %v", err)
	}
	var out map[string]interface{}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("json unmarshal failed: %v", err)
	}
	checks := map[string]interface{}{
		"id":    "1",
		"name":  "order-num",
		"label": "Order",
		"numod": "date",
		"nupre": "ORD",
		"nunex": "001",
		"notes": "order number generator",
	}
	for k, want := range checks {
		got, ok := out[k]
		if !ok {
			t.Errorf("missing json key %q", k)
			continue
		}
		if fmt.Sprintf("%v", got) != fmt.Sprintf("%v", want) {
			t.Errorf("key %q: want %v, got %v", k, want, got)
		}
	}
	if nulen, ok := out["nulen"]; !ok {
		t.Error("missing json key 'nulen'")
	} else if nulen.(float64) != 5 {
		t.Errorf("key 'nulen': want 5, got %v", nulen)
	}
}

// --------------- API handler tests ---------------

func TestGet_Pagination(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	mock.ExpectQuery("SELECT count").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

	rows := sqlmock.NewRows([]string{
		"id", "name", "label", "numod", "nupre", "nunex", "nulen", "cudat", "notes", "ornum",
	}).
		AddRow("1", "order-gen", "Order", "date", "ORD", "001", 5, 0, "order gen", 1).
		AddRow("2", "invoice-gen", "Invoice", "seq", "INV", "100", 6, 0, "invoice gen", 2)
	mock.ExpectQuery("SELECT").WillReturnRows(rows)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/tool/num?pageNum=1&pageSize=10", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if resp["code"].(float64) != 200 {
		t.Errorf("expected code 200, got %v", resp["code"])
	}
	data := resp["data"].(map[string]interface{})
	rowsData := data["rows"].([]interface{})
	if len(rowsData) != 2 {
		t.Errorf("expected 2 rows, got %d", len(rowsData))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestGetInfo_Found(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	rows := sqlmock.NewRows([]string{
		"id", "name", "label", "numod", "nupre", "nunex", "nulen", "cudat", "notes", "ornum",
	}).AddRow("42", "receipt-gen", "Receipt", "random", "RCP", "500", 4, 0, "receipt numbers", 3)
	mock.ExpectQuery("SELECT").WillReturnRows(rows)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/tool/num/info/42", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["code"].(float64) != 200 {
		t.Errorf("expected code 200, got %v", resp["code"])
	}
	data := resp["data"].(map[string]interface{})
	if data["numod"] != "random" {
		t.Errorf("expected numod 'random', got %v", data["numod"])
	}
	if data["nupre"] != "RCP" {
		t.Errorf("expected nupre 'RCP', got %v", data["nupre"])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestGetInfo_NotFound(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	rows := sqlmock.NewRows([]string{
		"id", "name", "label", "numod", "nupre", "nunex", "nulen", "cudat", "notes", "ornum",
	})
	mock.ExpectQuery("SELECT").WillReturnRows(rows)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/tool/num/info/999", nil)
	router.ServeHTTP(w, req)

	// GetInfo panics with R.ReturnFailMsg when not found; gin.Recovery catches it and returns 500
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPost_DateMode(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `tool_num`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	body := `{"id":"10","name":"order-gen","label":"Order","numod":"date","nupre":"ORD","nunex":"001","nulen":5,"notes":"date mode order"}`
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/tool/num", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d; body: %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["code"].(float64) != 200 {
		t.Errorf("expected code 200, got %v", resp["code"])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPost_SeqMode(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `tool_num`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	body := `{"id":"11","name":"invoice-gen","label":"Invoice","numod":"seq","nupre":"INV","nunex":"100","nulen":6,"notes":"sequential invoice"}`
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/tool/num", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d; body: %s", w.Code, w.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPost_RandomMode(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `tool_num`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	body := `{"id":"12","name":"ticket-gen","label":"Ticket","numod":"random","nupre":"TKT","nunex":"000","nulen":8,"notes":"random ticket"}`
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/tool/num", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d; body: %s", w.Code, w.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPost_DifferentPrefixes(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
		mode   string
	}{
		{"empty prefix", "", "seq"},
		{"short prefix", "A", "date"},
		{"long prefix", "WAREHOUSE-ITEM", "seq"},
		{"numeric prefix", "2025", "date"},
		{"special chars prefix", "ORD-#", "random"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := setupTestDB(t)
			router := setupRouter()

			mock.ExpectBegin()
			mock.ExpectExec("INSERT INTO `tool_num`").WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectCommit()

			body := fmt.Sprintf(
				`{"id":"99","name":"gen-%s","label":"Test","numod":"%s","nupre":"%s","nunex":"001","nulen":4,"notes":"prefix test"}`,
				tc.prefix, tc.mode, tc.prefix,
			)
			w := httptest.NewRecorder()
			req, _ := http.NewRequest("POST", "/tool/num", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d; body: %s", w.Code, w.Body.String())
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unfulfilled expectations: %v", err)
			}
		})
	}
}

func TestPut(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `tool_num`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	body := `{"id":"10","name":"order-gen-v2","label":"OrderV2","numod":"seq","nupre":"ORD2","nunex":"200","nulen":6,"notes":"updated"}`
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("PUT", "/tool/num", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d; body: %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["code"].(float64) != 200 {
		t.Errorf("expected code 200, got %v", resp["code"])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestDelete_Single(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `tool_num`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("DELETE", "/tool/num/10", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d; body: %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["code"].(float64) != 200 {
		t.Errorf("expected code 200, got %v", resp["code"])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestDelete_Multiple(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `tool_num`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `tool_num`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("DELETE", "/tool/num/10,11", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d; body: %s", w.Code, w.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestGet_MixedModesAndPrefixes(t *testing.T) {
	mock := setupTestDB(t)
	router := setupRouter()

	mock.ExpectQuery("SELECT count").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))

	rows := sqlmock.NewRows([]string{
		"id", "name", "label", "numod", "nupre", "nunex", "nulen", "cudat", "notes", "ornum",
	}).
		AddRow("1", "order-gen", "Order", "date", "ORD", "001", 5, 0, "date mode", 1).
		AddRow("2", "invoice-gen", "Invoice", "seq", "INV", "100", 6, 0, "seq mode", 2).
		AddRow("3", "ticket-gen", "Ticket", "random", "TKT", "000", 8, 0, "random mode", 3)
	mock.ExpectQuery("SELECT").WillReturnRows(rows)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/tool/num?pageNum=1&pageSize=10", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	data := resp["data"].(map[string]interface{})
	rowsData := data["rows"].([]interface{})
	if len(rowsData) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(rowsData))
	}

	expectedModes := []string{"date", "seq", "random"}
	expectedPrefixes := []string{"ORD", "INV", "TKT"}
	for i, row := range rowsData {
		r := row.(map[string]interface{})
		if r["numod"] != expectedModes[i] {
			t.Errorf("row %d: expected numod %q, got %v", i, expectedModes[i], r["numod"])
		}
		if r["nupre"] != expectedPrefixes[i] {
			t.Errorf("row %d: expected nupre %q, got %v", i, expectedPrefixes[i], r["nupre"])
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
