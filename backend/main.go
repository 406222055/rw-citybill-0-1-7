package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type OrderStatus string

const (
	StatusDraft     OrderStatus = "draft"
	StatusSettled   OrderStatus = "settled"
	StatusPaid      OrderStatus = "paid"
	StatusCancelled OrderStatus = "cancelled"
)

type AppealStatus string

const (
	AppealPending    AppealStatus = "pending"
	AppealProcessing AppealStatus = "processing"
	AppealResolved   AppealStatus = "resolved"
	AppealRejected   AppealStatus = "rejected"
)

type Order struct {
	ID               string      `json:"id"`
	OrderNo          string      `json:"orderNo"`
	CustomerName     string      `json:"customerName"`
	Origin           string      `json:"origin"`
	Destination      string      `json:"destination"`
	VehicleType      string      `json:"vehicleType"`
	DistanceKM       float64     `json:"distanceKm"`
	WeightKG         float64     `json:"weightKg"`
	Urgent           bool        `json:"urgent"`
	Remark           string      `json:"remark"`
	BaseFee          int         `json:"baseFee"`
	DistanceFee      int         `json:"distanceFee"`
	WeightFee        int         `json:"weightFee"`
	UrgentFee        int         `json:"urgentFee"`
	TotalFee         int         `json:"totalFee"`
	Status           OrderStatus `json:"status"`
	SettlementID     string      `json:"settlementId,omitempty"`
	CreatedAt        time.Time   `json:"createdAt"`
	SettledAt        *time.Time  `json:"settledAt,omitempty"`
	PaidAt           *time.Time  `json:"paidAt,omitempty"`
	CancelledAt      *time.Time  `json:"cancelledAt,omitempty"`
	PaymentMethod    string      `json:"paymentMethod,omitempty"`
	SettlementRemark string      `json:"settlementRemark,omitempty"`
}

type Settlement struct {
	ID            string     `json:"id"`
	SettlementNo  string     `json:"settlementNo"`
	OrderID       string     `json:"orderId"`
	OrderNo       string     `json:"orderNo"`
	CustomerName  string     `json:"customerName"`
	ReceivableFee int        `json:"receivableFee"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	PaidAt        *time.Time `json:"paidAt,omitempty"`
	PaymentMethod string     `json:"paymentMethod,omitempty"`
	Remark        string     `json:"remark,omitempty"`
}

type AuditLog struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"orderId"`
	Action    string    `json:"action"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type CustomerAccessCode struct {
	ID           string    `json:"id"`
	CustomerName string    `json:"customerName"`
	AccessCode   string    `json:"accessCode"`
	CreatedAt    time.Time `json:"createdAt"`
}

type Appeal struct {
	ID             string       `json:"id"`
	OrderID        string       `json:"orderId"`
	OrderNo        string       `json:"orderNo"`
	CustomerName   string       `json:"customerName"`
	Reason         string       `json:"reason"`
	Status         AppealStatus `json:"status"`
	Conclusion     string       `json:"conclusion,omitempty"`
	InternalRemark string       `json:"internalRemark,omitempty"`
	CreatedAt      time.Time    `json:"createdAt"`
	ResolvedAt     *time.Time   `json:"resolvedAt,omitempty"`
}

type CustomerAppeal struct {
	ID           string       `json:"id"`
	OrderID      string       `json:"orderId"`
	OrderNo      string       `json:"orderNo"`
	Reason       string       `json:"reason"`
	Status       AppealStatus `json:"status"`
	Conclusion   string       `json:"conclusion,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	ResolvedAt   *time.Time   `json:"resolvedAt,omitempty"`
}

type StoreData struct {
	Orders              []Order              `json:"orders"`
	Settlements         []Settlement         `json:"settlements"`
	AuditLogs           []AuditLog           `json:"auditLogs"`
	CustomerAccessCodes []CustomerAccessCode `json:"customerAccessCodes"`
	Appeals             []Appeal             `json:"appeals"`
}

type App struct {
	mu         sync.Mutex
	dataFile   string
	data       StoreData
	sessions   map[string]string
	sessMu     sync.Mutex
	adminToken string
	adminMu    sync.Mutex
}

type createOrderRequest struct {
	CustomerName string  `json:"customerName"`
	Origin       string  `json:"origin"`
	Destination  string  `json:"destination"`
	VehicleType  string  `json:"vehicleType"`
	DistanceKM   float64 `json:"distanceKm"`
	WeightKG     float64 `json:"weightKg"`
	Urgent       bool    `json:"urgent"`
	Remark       string  `json:"remark"`
}

type settleRequest struct {
	Remark string `json:"remark"`
}

type payRequest struct {
	PaymentMethod string `json:"paymentMethod"`
}

type customerLoginRequest struct {
	AccessCode string `json:"accessCode"`
}

type submitAppealRequest struct {
	OrderID string `json:"orderId"`
	Reason  string `json:"reason"`
}

type processAppealRequest struct {
	Status         string `json:"status"`
	Conclusion     string `json:"conclusion"`
	InternalRemark string `json:"internalRemark"`
}

type adminLoginRequest struct {
	Password string `json:"password"`
}

const adminPassword = "citybill2026"

func main() {
	dataFile := os.Getenv("CITY_BILLING_DATA")
	if dataFile == "" {
		dataFile = filepath.Join(".", "data.json")
	}

	app := &App{dataFile: dataFile, sessions: make(map[string]string)}
	if err := app.load(); err != nil {
		log.Fatalf("load data: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/admin/login", app.handleAdminLogin)
	mux.HandleFunc("/api/admin/check", app.handleAdminCheck)
	mux.HandleFunc("/api/overview", app.requireAdmin(app.handleOverview))
	mux.HandleFunc("/api/orders", app.requireAdmin(app.handleOrders))
	mux.HandleFunc("/api/orders/", app.requireAdmin(app.handleOrderAction))
	mux.HandleFunc("/api/settlements", app.requireAdmin(app.handleSettlements))
	mux.HandleFunc("/api/audit-logs", app.requireAdmin(app.handleAuditLogs))
	mux.HandleFunc("/api/access-codes", app.requireAdmin(app.handleAccessCodes))
	mux.HandleFunc("/api/appeals", app.requireAdmin(app.handleAppeals))
	mux.HandleFunc("/api/appeals/", app.requireAdmin(app.handleAppealAction))
	mux.HandleFunc("/api/customer/login", app.handleCustomerLogin)
	mux.HandleFunc("/api/customer/overview", app.handleCustomerOverview)
	mux.HandleFunc("/api/customer/orders", app.handleCustomerOrders)
	mux.HandleFunc("/api/customer/appeals", app.handleCustomerAppeals)

	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	frontendDir := filepath.Clean(filepath.Join(filepath.Dir(exePath), "..", "frontend"))
	mux.Handle("/", http.FileServer(http.Dir(frontendDir)))

	addr := "127.0.0.1:8328"
	log.Printf("city billing service listening on http://%s", addr)
	if err := http.ListenAndServe(addr, withCORS(mux)); err != nil {
		log.Fatal(err)
	}
}

func (a *App) load() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	content, err := os.ReadFile(a.dataFile)
	if errors.Is(err, os.ErrNotExist) {
		now := time.Now()
		a.data = StoreData{
			Orders: []Order{
				newSeedOrder("ORD-20260619-001", "星河便利店", "成都高新区仓", "天府三街门店", "van", 18.4, 320, false, now.Add(-3*time.Hour)),
				newSeedOrder("ORD-20260619-002", "锦城生鲜", "龙泉分拨中心", "春熙路前置仓", "truck", 31.2, 860, true, now.Add(-90*time.Minute)),
			},
			Settlements:         []Settlement{},
			AuditLogs:           []AuditLog{},
			CustomerAccessCodes: []CustomerAccessCode{},
			Appeals:             []Appeal{},
		}
		for i := range a.data.Orders {
			a.data.Orders[i].ID = newID("ord")
			a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
				ID:        newID("log"),
				OrderID:   a.data.Orders[i].ID,
				Action:    "seed",
				Message:   "初始化演示订单",
				CreatedAt: a.data.Orders[i].CreatedAt,
			})
		}
		for i := range a.data.Orders {
			a.ensureAccessCodeLocked(a.data.Orders[i].CustomerName)
		}
		return a.saveLocked()
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		a.data = StoreData{}
		return nil
	}
	return json.Unmarshal(content, &a.data)
}

func newSeedOrder(orderNo, customer, origin, destination, vehicle string, distance, weight float64, urgent bool, createdAt time.Time) Order {
	order := Order{
		OrderNo:      orderNo,
		CustomerName: customer,
		Origin:       origin,
		Destination:  destination,
		VehicleType:  vehicle,
		DistanceKM:   distance,
		WeightKG:     weight,
		Urgent:       urgent,
		Status:       StatusDraft,
		CreatedAt:    createdAt,
		Remark:       "种子演示数据",
	}
	applyPricing(&order)
	return order
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	var totalOrders, draftOrders, settledOrders, paidOrders, cancelledOrders int
	var receivable, paid int
	for _, order := range a.data.Orders {
		totalOrders++
		switch order.Status {
		case StatusDraft:
			draftOrders++
			receivable += order.TotalFee
		case StatusSettled:
			settledOrders++
			receivable += order.TotalFee
		case StatusPaid:
			paidOrders++
			paid += order.TotalFee
		case StatusCancelled:
			cancelledOrders++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totalOrders":     totalOrders,
		"draftOrders":     draftOrders,
		"settledOrders":   settledOrders,
		"paidOrders":      paidOrders,
		"cancelledOrders": cancelledOrders,
		"receivableFee":   receivable,
		"paidFee":         paid,
	})
}

func (a *App) handleOrders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		orders := append([]Order(nil), a.data.Orders...)
		a.mu.Unlock()
		sort.Slice(orders, func(i, j int) bool {
			return orders[i].CreatedAt.After(orders[j].CreatedAt)
		})
		writeJSON(w, http.StatusOK, orders)
	case http.MethodPost:
		var req createOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		order, err := buildOrder(req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.mu.Lock()
		a.data.Orders = append(a.data.Orders, order)
		a.appendAuditLocked(order.ID, "create", "创建订单并完成自动计费")
		a.ensureAccessCodeLocked(order.CustomerName)
		err = a.saveLocked()
		a.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存订单失败")
			return
		}
		writeJSON(w, http.StatusCreated, order)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleOrderAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/orders/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	id, action := parts[0], parts[1]
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch action {
	case "settle":
		var req settleRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.settleOrder(w, id, req.Remark)
	case "pay":
		var req payRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.payOrder(w, id, req.PaymentMethod)
	case "cancel":
		a.cancelOrder(w, id)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) settleOrder(w http.ResponseWriter, orderID, remark string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusDraft {
		writeError(w, http.StatusConflict, "只有待结算订单可以生成结算单")
		return
	}
	now := time.Now()
	settlement := Settlement{
		ID:            newID("set"),
		SettlementNo:  nextBizNo("SET"),
		OrderID:       order.ID,
		OrderNo:       order.OrderNo,
		CustomerName:  order.CustomerName,
		ReceivableFee: order.TotalFee,
		Status:        "unpaid",
		CreatedAt:     now,
		Remark:        strings.TrimSpace(remark),
	}
	order.Status = StatusSettled
	order.SettlementID = settlement.ID
	order.SettledAt = &now
	order.SettlementRemark = settlement.Remark
	a.data.Settlements = append(a.data.Settlements, settlement)
	a.appendAuditLocked(order.ID, "settle", "生成结算单 "+settlement.SettlementNo)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存结算单失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order, "settlement": settlement})
}

func (a *App) payOrder(w http.ResponseWriter, orderID, paymentMethod string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusSettled {
		writeError(w, http.StatusConflict, "只有已出结算单的订单可以确认收款")
		return
	}
	paymentMethod = strings.TrimSpace(paymentMethod)
	if paymentMethod == "" {
		writeError(w, http.StatusBadRequest, "请选择收款方式")
		return
	}

	now := time.Now()
	order.Status = StatusPaid
	order.PaidAt = &now
	order.PaymentMethod = paymentMethod

	for i := range a.data.Settlements {
		if a.data.Settlements[i].ID == order.SettlementID {
			a.data.Settlements[i].Status = "paid"
			a.data.Settlements[i].PaidAt = &now
			a.data.Settlements[i].PaymentMethod = paymentMethod
			break
		}
	}
	a.appendAuditLocked(order.ID, "pay", "确认收款："+paymentMethod)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存收款状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) cancelOrder(w http.ResponseWriter, orderID string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status == StatusPaid {
		writeError(w, http.StatusConflict, "已收款订单不能取消")
		return
	}
	if order.Status == StatusCancelled {
		writeError(w, http.StatusConflict, "订单已取消")
		return
	}
	now := time.Now()
	order.Status = StatusCancelled
	order.CancelledAt = &now
	a.appendAuditLocked(order.ID, "cancel", "取消订单")

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存取消状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) handleSettlements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	settlements := append([]Settlement(nil), a.data.Settlements...)
	a.mu.Unlock()
	sort.Slice(settlements, func(i, j int) bool {
		return settlements[i].CreatedAt.After(settlements[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, settlements)
}

func (a *App) handleAuditLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	logs := append([]AuditLog(nil), a.data.AuditLogs...)
	a.mu.Unlock()
	sort.Slice(logs, func(i, j int) bool {
		return logs[i].CreatedAt.After(logs[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, logs)
}

func (a *App) handleAccessCodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	codes := append([]CustomerAccessCode(nil), a.data.CustomerAccessCodes...)
	a.mu.Unlock()
	sort.Slice(codes, func(i, j int) bool {
		return codes[i].CreatedAt.After(codes[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, codes)
}

func (a *App) handleCustomerLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req customerLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return
	}
	code := strings.TrimSpace(req.AccessCode)
	if code == "" {
		writeError(w, http.StatusBadRequest, "请输入识别码")
		return
	}
	a.mu.Lock()
	var customerName string
	for _, ac := range a.data.CustomerAccessCodes {
		if ac.AccessCode == code {
			customerName = ac.CustomerName
			break
		}
	}
	a.mu.Unlock()
	if customerName == "" {
		writeError(w, http.StatusUnauthorized, "识别码无效")
		return
	}
	token := newID("ctok")
	a.sessMu.Lock()
	a.sessions[token] = customerName
	a.sessMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{
		"token":        token,
		"customerName": customerName,
	})
}

func (a *App) getCustomerFromToken(r *http.Request) string {
	token := strings.TrimSpace(r.Header.Get("X-Customer-Token"))
	if token == "" {
		return ""
	}
	a.sessMu.Lock()
	name, ok := a.sessions[token]
	a.sessMu.Unlock()
	if !ok {
		return ""
	}
	return name
}

func (a *App) handleCustomerOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	customerName := a.getCustomerFromToken(r)
	if customerName == "" {
		writeError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	var totalOrders, draftOrders, settledOrders, paidOrders, cancelledOrders int
	var totalFee, paidFee int
	for _, order := range a.data.Orders {
		if order.CustomerName != customerName {
			continue
		}
		totalOrders++
		totalFee += order.TotalFee
		switch order.Status {
		case StatusDraft:
			draftOrders++
		case StatusSettled:
			settledOrders++
		case StatusPaid:
			paidOrders++
			paidFee += order.TotalFee
		case StatusCancelled:
			cancelledOrders++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"customerName":    customerName,
		"totalOrders":     totalOrders,
		"draftOrders":     draftOrders,
		"settledOrders":   settledOrders,
		"paidOrders":      paidOrders,
		"cancelledOrders": cancelledOrders,
		"totalFee":        totalFee,
		"paidFee":         paidFee,
		"pendingFee":      totalFee - paidFee,
	})
}

func (a *App) handleCustomerOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	customerName := a.getCustomerFromToken(r)
	if customerName == "" {
		writeError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	a.mu.Lock()
	orders := make([]Order, 0)
	for _, order := range a.data.Orders {
		if order.CustomerName == customerName {
			orders = append(orders, order)
		}
	}
	a.mu.Unlock()
	sort.Slice(orders, func(i, j int) bool {
		return orders[i].CreatedAt.After(orders[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, orders)
}

func (a *App) handleCustomerAppeals(w http.ResponseWriter, r *http.Request) {
	customerName := a.getCustomerFromToken(r)
	if customerName == "" {
		writeError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		result := make([]CustomerAppeal, 0)
		for _, ap := range a.data.Appeals {
			if ap.CustomerName != customerName {
				continue
			}
			result = append(result, CustomerAppeal{
				ID:         ap.ID,
				OrderID:    ap.OrderID,
				OrderNo:    ap.OrderNo,
				Reason:     ap.Reason,
				Status:     ap.Status,
				Conclusion: ap.Conclusion,
				CreatedAt:  ap.CreatedAt,
				ResolvedAt: ap.ResolvedAt,
			})
		}
		a.mu.Unlock()
		sort.Slice(result, func(i, j int) bool {
			return result[i].CreatedAt.After(result[j].CreatedAt)
		})
		writeJSON(w, http.StatusOK, result)

	case http.MethodPost:
		var req submitAppealRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		req.Reason = strings.TrimSpace(req.Reason)
		if req.OrderID == "" {
			writeError(w, http.StatusBadRequest, "请指定订单")
			return
		}
		if req.Reason == "" {
			writeError(w, http.StatusBadRequest, "请填写申诉原因")
			return
		}
		a.mu.Lock()
		idx := a.findOrderIndex(req.OrderID)
		if idx < 0 {
			a.mu.Unlock()
			writeError(w, http.StatusNotFound, "订单不存在")
			return
		}
		order := a.data.Orders[idx]
		if order.CustomerName != customerName {
			a.mu.Unlock()
			writeError(w, http.StatusForbidden, "无权对该订单发起申诉")
			return
		}
		for _, ap := range a.data.Appeals {
			if ap.OrderID == req.OrderID && (ap.Status == AppealPending || ap.Status == AppealProcessing) {
				a.mu.Unlock()
				writeError(w, http.StatusConflict, "该订单已有进行中的申诉")
				return
			}
		}
		appeal := Appeal{
			ID:           newID("ap"),
			OrderID:      order.ID,
			OrderNo:      order.OrderNo,
			CustomerName: order.CustomerName,
			Reason:       req.Reason,
			Status:       AppealPending,
			CreatedAt:    time.Now(),
		}
		a.data.Appeals = append(a.data.Appeals, appeal)
		a.appendAuditLocked(order.ID, "appeal_create", "客户发起费用申诉")
		if err := a.saveLocked(); err != nil {
			a.mu.Unlock()
			writeError(w, http.StatusInternalServerError, "保存申诉失败")
			return
		}
		a.mu.Unlock()
		writeJSON(w, http.StatusCreated, CustomerAppeal{
			ID:         appeal.ID,
			OrderID:    appeal.OrderID,
			OrderNo:    appeal.OrderNo,
			Reason:     appeal.Reason,
			Status:     appeal.Status,
			Conclusion: appeal.Conclusion,
			CreatedAt:  appeal.CreatedAt,
			ResolvedAt: appeal.ResolvedAt,
		})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleAppeals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	appeals := append([]Appeal(nil), a.data.Appeals...)
	a.mu.Unlock()
	sort.Slice(appeals, func(i, j int) bool {
		return appeals[i].CreatedAt.After(appeals[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, appeals)
}

func (a *App) handleAppealAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/appeals/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	id, action := parts[0], parts[1]
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch action {
	case "process":
		a.processAppeal(w, r, id)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) processAppeal(w http.ResponseWriter, r *http.Request, appealID string) {
	var req processAppealRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return
	}
	req.Conclusion = strings.TrimSpace(req.Conclusion)
	if req.Conclusion == "" {
		writeError(w, http.StatusBadRequest, "关闭申诉前必须填写处理结论")
		return
	}
	if req.Status != string(AppealResolved) && req.Status != string(AppealRejected) {
		writeError(w, http.StatusBadRequest, "处理状态必须为 resolved 或 rejected")
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	idx := -1
	for i := range a.data.Appeals {
		if a.data.Appeals[i].ID == appealID {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeError(w, http.StatusNotFound, "申诉不存在")
		return
	}
	appeal := &a.data.Appeals[idx]
	if appeal.Status != AppealPending && appeal.Status != AppealProcessing {
		writeError(w, http.StatusConflict, "该申诉已处理完成")
		return
	}

	now := time.Now()
	appeal.Status = AppealStatus(req.Status)
	appeal.Conclusion = req.Conclusion
	appeal.InternalRemark = strings.TrimSpace(req.InternalRemark)
	appeal.ResolvedAt = &now

	a.appendAuditLocked(appeal.OrderID, "appeal_resolve", "处理申诉："+string(appeal.Status)+"，结论："+appeal.Conclusion)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存处理结果失败")
		return
	}
	writeJSON(w, http.StatusOK, appeal)
}

func (a *App) ensureAccessCodeLocked(customerName string) {
	for _, ac := range a.data.CustomerAccessCodes {
		if ac.CustomerName == customerName {
			return
		}
	}
	a.data.CustomerAccessCodes = append(a.data.CustomerAccessCodes, CustomerAccessCode{
		ID:           newID("cac"),
		CustomerName: customerName,
		AccessCode:   generateAccessCode(),
		CreatedAt:    time.Now(),
	})
}

func generateAccessCode() string {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	code := make([]byte, 8)
	for i := range code {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		code[i] = charset[n.Int64()]
	}
	return string(code)
}

func buildOrder(req createOrderRequest) (Order, error) {
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.Origin = strings.TrimSpace(req.Origin)
	req.Destination = strings.TrimSpace(req.Destination)
	req.VehicleType = strings.TrimSpace(req.VehicleType)
	if req.CustomerName == "" || req.Origin == "" || req.Destination == "" {
		return Order{}, errors.New("客户、起点和终点都不能为空")
	}
	if req.VehicleType == "" {
		req.VehicleType = "van"
	}
	if req.DistanceKM <= 0 {
		return Order{}, errors.New("配送公里数必须大于 0")
	}
	if req.WeightKG <= 0 {
		return Order{}, errors.New("货物重量必须大于 0")
	}
	order := Order{
		ID:           newID("ord"),
		OrderNo:      nextBizNo("ORD"),
		CustomerName: req.CustomerName,
		Origin:       req.Origin,
		Destination:  req.Destination,
		VehicleType:  req.VehicleType,
		DistanceKM:   req.DistanceKM,
		WeightKG:     req.WeightKG,
		Urgent:       req.Urgent,
		Remark:       strings.TrimSpace(req.Remark),
		Status:       StatusDraft,
		CreatedAt:    time.Now(),
	}
	applyPricing(&order)
	return order, nil
}

func applyPricing(order *Order) {
	baseFeeByVehicle := map[string]int{
		"bike":  1500,
		"van":   2800,
		"truck": 4600,
	}
	base, ok := baseFeeByVehicle[order.VehicleType]
	if !ok {
		base = baseFeeByVehicle["van"]
		order.VehicleType = "van"
	}
	order.BaseFee = base
	order.DistanceFee = int(math.Round(order.DistanceKM * 420))
	overWeight := math.Max(0, order.WeightKG-100)
	order.WeightFee = int(math.Round(overWeight * 8))
	if order.Urgent {
		order.UrgentFee = int(math.Round(float64(order.BaseFee+order.DistanceFee+order.WeightFee) * 0.18))
	}
	order.TotalFee = order.BaseFee + order.DistanceFee + order.WeightFee + order.UrgentFee
}

func (a *App) findOrderIndex(id string) int {
	for i := range a.data.Orders {
		if a.data.Orders[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) appendAuditLocked(orderID, action, message string) {
	a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
		ID:        newID("log"),
		OrderID:   orderID,
		Action:    action,
		Message:   message,
		CreatedAt: time.Now(),
	})
}

func (a *App) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(a.dataFile), 0755); err != nil {
		return err
	}
	content, err := json.MarshalIndent(a.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.dataFile, content, 0644)
}

func nextBizNo(prefix string) string {
	return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102-150405"), time.Now().Nanosecond()%10000)
}

func newID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return prefix + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Admin-Token, X-Customer-Token")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req adminLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return
	}
	if req.Password != adminPassword {
		writeError(w, http.StatusUnauthorized, "密码错误")
		return
	}
	token := newID("adm")
	a.adminMu.Lock()
	a.adminToken = token
	a.adminMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (a *App) handleAdminCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !a.isAdminAuthenticated(r) {
		writeError(w, http.StatusUnauthorized, "未登录")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) isAdminAuthenticated(r *http.Request) bool {
	token := strings.TrimSpace(r.Header.Get("X-Admin-Token"))
	if token == "" {
		return false
	}
	a.adminMu.Lock()
	match := a.adminToken == token && a.adminToken != ""
	a.adminMu.Unlock()
	return match
}

func (a *App) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.isAdminAuthenticated(r) {
			writeError(w, http.StatusUnauthorized, "请先登录管理后台")
			return
		}
		next(w, r)
	}
}
