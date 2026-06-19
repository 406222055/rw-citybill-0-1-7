const api = {
  adminLogin: "/api/admin/login",
  adminCheck: "/api/admin/check",
  overview: "/api/overview",
  orders: "/api/orders",
  settlements: "/api/settlements",
  auditLogs: "/api/audit-logs",
  accessCodes: "/api/access-codes",
  appeals: "/api/appeals",
};

const stateText = {
  draft: "待结算",
  settled: "待收款",
  paid: "已收款",
  cancelled: "已取消",
};

const appealStateText = {
  pending: "待处理",
  processing: "处理中",
  resolved: "已同意",
  rejected: "已驳回",
};

const vehicleText = {
  bike: "电动车",
  van: "面包车",
  truck: "厢货",
};

const money = (cent) => `¥${(cent / 100).toFixed(2)}`;

function fmtTime(value) {
  if (!value) return "-";
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

let adminToken = "";

async function request(url, options = {}) {
  const headers = { "Content-Type": "application/json" };
  if (adminToken) {
    headers["X-Admin-Token"] = adminToken;
  }
  const res = await fetch(url, {
    ...options,
    headers: { ...headers, ...(options.headers || {}) },
  });
  const data = await res.json().catch(() => ({}));
  if (res.status === 401) {
    adminLogout();
  }
  if (!res.ok) {
    throw new Error(data.error || "请求失败");
  }
  return data;
}

async function adminLogin(password) {
  const res = await fetch(api.adminLogin, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ password }),
  });
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error || "登录失败");
  }
  adminToken = data.token;
  sessionStorage.setItem("adminToken", adminToken);
  showAdminApp();
  await loadAll();
}

function adminLogout() {
  adminToken = "";
  sessionStorage.removeItem("adminToken");
  document.querySelector("#adminLoginOverlay").style.display = "flex";
  document.querySelector("#adminApp").style.display = "none";
  document.querySelector("#adminPasswordInput").value = "";
}

function showAdminApp() {
  document.querySelector("#adminLoginOverlay").style.display = "none";
  document.querySelector("#adminApp").style.display = "";
}

async function checkAdminSession() {
  if (!adminToken) return false;
  try {
    const res = await fetch(api.adminCheck, {
      headers: { "X-Admin-Token": adminToken },
    });
    return res.ok;
  } catch {
    return false;
  }
}

async function loadAll() {
  const [overview, orders, settlements, logs, appeals, codes] = await Promise.all([
    request(api.overview),
    request(api.orders),
    request(api.settlements),
    request(api.auditLogs),
    request(api.appeals),
    request(api.accessCodes),
  ]);
  renderStats(overview);
  renderOrders(orders || []);
  renderSettlements(settlements || []);
  renderAuditLogs(logs || []);
  renderAppeals(appeals || []);
  renderAccessCodes(codes || []);
}

function renderStats(data) {
  const items = [
    ["订单总数", data.totalOrders],
    ["待结应收", money(data.receivableFee)],
    ["已收金额", money(data.paidFee)],
    ["待收订单", data.settledOrders],
  ];
  document.querySelector("#stats").innerHTML = items
    .map(([label, value]) => `<div class="stat"><span>${label}</span><strong>${value}</strong></div>`)
    .join("");
}

function renderOrders(orders) {
  document.querySelector("#orderCount").textContent = `${orders.length} 单`;
  document.querySelector("#orderRows").innerHTML = orders
    .map((order) => {
      const canSettle = order.status === "draft";
      const canPay = order.status === "settled";
      const canCancel = order.status === "draft" || order.status === "settled";
      return `
        <tr>
          <td>
            <strong>${order.orderNo}</strong>
            <div class="route">${fmtTime(order.createdAt)}</div>
          </td>
          <td>
            ${escapeHtml(order.customerName)}
            <div class="route">${vehicleText[order.vehicleType] || order.vehicleType}${order.urgent ? " / 加急" : ""}</div>
          </td>
          <td>
            ${escapeHtml(order.origin)}
            <div class="route">到 ${escapeHtml(order.destination)}，${order.distanceKm} km，${order.weightKg} kg</div>
          </td>
          <td>
            <div class="fee">${money(order.totalFee)}</div>
            <div class="route">基础 ${money(order.baseFee)} / 里程 ${money(order.distanceFee)} / 重量 ${money(order.weightFee)}</div>
          </td>
          <td><span class="tag ${order.status}">${stateText[order.status]}</span></td>
          <td>
            <div class="actions">
              ${canSettle ? `<button onclick="settleOrder('${order.id}')">生成结算单</button>` : ""}
              ${canPay ? `<button class="secondary" onclick="payOrder('${order.id}')">确认收款</button>` : ""}
              ${canCancel ? `<button class="warn" onclick="cancelOrder('${order.id}')">取消</button>` : ""}
            </div>
          </td>
        </tr>
      `;
    })
    .join("");
}

function renderSettlements(items) {
  document.querySelector("#settlementList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无结算单</p>`
      : items
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${item.settlementNo}</span>
                <span>${money(item.receivableFee)}</span>
              </div>
              <p>${escapeHtml(item.customerName)} / ${item.orderNo}</p>
              <p>${item.status === "paid" ? "已收款" : "待收款"}，${fmtTime(item.createdAt)}</p>
            </div>
          `,
          )
          .join("");
}

function renderAppeals(items) {
  const pendingCount = items.filter((a) => a.status === "pending" || a.status === "processing").length;
  document.querySelector("#appealCount").textContent = pendingCount > 0 ? `${pendingCount} 条待处理` : "无待处理";
  document.querySelector("#appealList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无申诉</p>`
      : items
          .map(
            (item) => `
            <div class="item appeal-item">
              <div class="item-head">
                <span>${item.orderNo} — ${escapeHtml(item.customerName)}</span>
                <span class="tag tag-appeal-${item.status}">${appealStateText[item.status] || item.status}</span>
              </div>
              <p><strong>原因：</strong>${escapeHtml(item.reason)}</p>
              ${item.conclusion ? `<p><strong>结论：</strong>${escapeHtml(item.conclusion)}</p>` : ""}
              ${item.internalRemark ? `<p class="internal-remark"><strong>内部备注：</strong>${escapeHtml(item.internalRemark)}</p>` : ""}
              <p>${fmtTime(item.createdAt)}${item.resolvedAt ? " → " + fmtTime(item.resolvedAt) : ""}</p>
              ${(item.status === "pending" || item.status === "processing") ? `<button onclick="openAppealModal('${item.id}','${item.orderNo}', '${escapeHtml(item.customerName)}')">处理</button>` : ""}
            </div>
          `,
          )
          .join("");
}

function renderAccessCodes(codes) {
  document.querySelector("#codeRows").innerHTML =
    codes.length === 0
      ? `<tr><td colspan="3" class="message">暂无客户识别码</td></tr>`
      : codes
          .map(
            (c) => `
            <tr>
              <td>${escapeHtml(c.customerName)}</td>
              <td><code class="access-code">${c.accessCode}</code></td>
              <td>${fmtTime(c.createdAt)}</td>
            </tr>
          `,
          )
          .join("");
}

let currentAppealId = null;

function openAppealModal(id, orderNo, customerName) {
  currentAppealId = id;
  document.querySelector("#appealModalInfo").textContent = `订单 ${orderNo} — ${customerName}`;
  document.querySelector("#appealConclusion").value = "";
  document.querySelector("#appealInternalRemark").value = "";
  document.querySelector("#appealModal").style.display = "flex";
}

function closeAppealModal() {
  currentAppealId = null;
  document.querySelector("#appealModal").style.display = "none";
}

async function submitAppealProcess(status) {
  const conclusion = document.querySelector("#appealConclusion").value.trim();
  const internalRemark = document.querySelector("#appealInternalRemark").value.trim();
  if (!conclusion) {
    alert("关闭申诉前必须填写处理结论");
    return;
  }
  if (!currentAppealId) return;
  await runAction(() =>
    request(`/api/appeals/${currentAppealId}/process`, {
      method: "POST",
      body: JSON.stringify({ status, conclusion, internalRemark }),
    }),
  );
  closeAppealModal();
}

async function settleOrder(id) {
  await runAction(() =>
    request(`/api/orders/${id}/settle`, {
      method: "POST",
      body: JSON.stringify({ remark: "前端确认生成结算单" }),
    }),
  );
}

async function payOrder(id) {
  const paymentMethod = window.prompt("请输入收款方式", "bank");
  if (!paymentMethod) return;
  await runAction(() =>
    request(`/api/orders/${id}/pay`, {
      method: "POST",
      body: JSON.stringify({ paymentMethod }),
    }),
  );
}

async function cancelOrder(id) {
  if (!window.confirm("确认取消该订单？")) return;
  await runAction(() => request(`/api/orders/${id}/cancel`, { method: "POST" }));
}

async function runAction(action) {
  try {
    await action();
    await loadAll();
  } catch (err) {
    alert(err.message);
  }
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

document.querySelector("#adminLoginForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const password = document.querySelector("#adminPasswordInput").value;
  const msg = document.querySelector("#adminLoginMsg");
  try {
    await adminLogin(password);
    msg.textContent = "";
  } catch (err) {
    msg.textContent = err.message;
  }
});

document.querySelector("#adminLogoutBtn").addEventListener("click", adminLogout);

document.querySelector("#refreshBtn").addEventListener("click", loadAll);

document.querySelector("#orderForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const formData = new FormData(form);
  const payload = {
    customerName: formData.get("customerName"),
    origin: formData.get("origin"),
    destination: formData.get("destination"),
    vehicleType: formData.get("vehicleType"),
    distanceKm: Number(formData.get("distanceKm")),
    weightKg: Number(formData.get("weightKg")),
    urgent: formData.get("urgent") === "on",
    remark: formData.get("remark"),
  };
  const msg = document.querySelector("#formMsg");
  try {
    await request(api.orders, { method: "POST", body: JSON.stringify(payload) });
    form.reset();
    form.vehicleType.value = "van";
    form.distanceKm.value = "12";
    form.weightKg.value = "180";
    msg.textContent = "订单已创建，费用已计算。";
    await loadAll();
  } catch (err) {
    msg.textContent = err.message;
  }
});

(async () => {
  const savedToken = sessionStorage.getItem("adminToken");
  if (savedToken) {
    adminToken = savedToken;
    const valid = await checkAdminSession();
    if (valid) {
      showAdminApp();
      await loadAll();
      return;
    }
  }
  adminLogout();
})();
