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

let customerToken = "";
let currentCustomer = "";

async function apiRequest(url, options = {}) {
  const headers = { "Content-Type": "application/json" };
  if (customerToken) {
    headers["X-Customer-Token"] = customerToken;
  }
  const res = await fetch(url, {
    ...options,
    headers: { ...headers, ...(options.headers || {}) },
  });
  const data = await res.json().catch(() => ({}));
  if (res.status === 401) {
    logout();
  }
  if (!res.ok) {
    throw new Error(data.error || "请求失败");
  }
  return data;
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

async function login(accessCode) {
  const result = await apiRequest("/api/customer/login", {
    method: "POST",
    body: JSON.stringify({ accessCode }),
  });
  customerToken = result.token;
  currentCustomer = result.customerName;
  sessionStorage.setItem("customerToken", customerToken);
  sessionStorage.setItem("customerName", currentCustomer);
  showCustomerContent();
  await loadCustomerData();
}

function logout() {
  customerToken = "";
  currentCustomer = "";
  sessionStorage.removeItem("customerToken");
  sessionStorage.removeItem("customerName");
  document.querySelector("#loginSection").style.display = "";
  document.querySelector("#customerContent").style.display = "none";
  document.querySelector("#customerNav").style.display = "none";
  document.querySelector("#logoutBtnSide").style.display = "none";
  document.querySelector("#accessCodeInput").value = "";
}

function showCustomerContent() {
  document.querySelector("#loginSection").style.display = "none";
  document.querySelector("#customerContent").style.display = "";
  document.querySelector("#customerNav").style.display = "";
  document.querySelector("#logoutBtnSide").style.display = "";
  document.querySelector("#customerSubtitle").textContent = `欢迎，${currentCustomer}`;
}

async function loadCustomerData() {
  const [overview, orders, appeals] = await Promise.all([
    apiRequest("/api/customer/overview"),
    apiRequest("/api/customer/orders"),
    apiRequest("/api/customer/appeals"),
  ]);
  renderCustomerStats(overview);
  renderCustomerOrders(orders || [], appeals || []);
  renderCustomerAppeals(appeals || []);
}

function renderCustomerStats(data) {
  const items = [
    ["订单总数", data.totalOrders],
    ["费用合计", money(data.totalFee)],
    ["待付金额", money(data.pendingFee ?? (data.totalFee - data.paidFee))],
    ["已付金额", money(data.paidFee)],
  ];
  const statusItems = [
    ["待结算", data.draftOrders],
    ["待收款", data.settledOrders],
    ["已收款", data.paidOrders],
    ["已取消", data.cancelledOrders],
  ];
  document.querySelector("#customerStats").innerHTML =
    items
      .map(([label, value]) => `<div class="stat"><span>${label}</span><strong>${value}</strong></div>`)
      .join("") +
    `<div class="stat-row"><span class="stat-row-title">各状态订单</span>
     <div class="stat-row-items">
       ${statusItems
         .map(
           ([label, value]) =>
             `<span class="stat-item"><span class="stat-item-label">${label}</span> <strong>${value}</strong></span>`,
         )
         .join("")}
     </div></div>`;
}

function renderCustomerOrders(orders, appeals) {
  document.querySelector("#cOrderCount").textContent = `${orders.length} 单`;
  const activeAppealOrderIds = new Set(
    appeals.filter((a) => a.status === "pending" || a.status === "processing").map((a) => a.orderId)
  );
  document.querySelector("#cOrderRows").innerHTML =
    orders.length === 0
      ? `<tr><td colspan="5" class="message">暂无订单</td></tr>`
      : orders
          .map((order) => {
            const hasActiveAppeal = activeAppealOrderIds.has(order.id);
            const canAppeal =
              !hasActiveAppeal &&
              (order.status === "settled" || order.status === "paid" || order.status === "draft");
            return `
        <tr>
          <td>
            <strong>${order.orderNo}</strong>
            <div class="route">${fmtTime(order.createdAt)}</div>
          </td>
          <td>
            ${escapeHtml(order.origin)}
            <div class="route">到 ${escapeHtml(order.destination)}</div>
          </td>
          <td>
            <div class="fee">${money(order.totalFee)}</div>
            <div class="route">基础 ${money(order.baseFee)} / 里程 ${money(order.distanceFee)} / 重量 ${money(order.weightFee)}${order.urgent ? " / 加急" : ""}</div>
          </td>
          <td><span class="tag ${order.status}">${stateText[order.status]}</span></td>
          <td>
            <div class="actions">
              ${canAppeal ? `<button class="warn" onclick="openAppealSubmitModal('${order.id}','${order.orderNo}', '${money(order.totalFee)}')">费用申诉</button>` : ""}
              ${hasActiveAppeal ? `<span class="tag tag-appeal-pending">申诉中</span>` : ""}
            </div>
          </td>
        </tr>
      `;
          })
          .join("");
}

function renderCustomerAppeals(appeals) {
  document.querySelector("#cAppealList").innerHTML =
    appeals.length === 0
      ? `<p class="message">暂无申诉记录</p>`
      : appeals
          .map(
            (item) => `
            <div class="item appeal-item">
              <div class="item-head">
                <span>${item.orderNo}</span>
                <span class="tag tag-appeal-${item.status}">${appealStateText[item.status] || item.status}</span>
              </div>
              <p><strong>原因：</strong>${escapeHtml(item.reason)}</p>
              ${item.conclusion ? `<p class="conclusion-text"><strong>处理结论：</strong>${escapeHtml(item.conclusion)}</p>` : ""}
              <p>${fmtTime(item.createdAt)}${item.resolvedAt ? " → " + fmtTime(item.resolvedAt) : ""}</p>
            </div>
          `,
          )
          .join("");
}

let appealOrderId = null;

function openAppealSubmitModal(orderId, orderNo, fee) {
  appealOrderId = orderId;
  document.querySelector("#appealOrderInfo").textContent = `订单 ${orderNo}，费用 ${fee}`;
  document.querySelector("#appealReason").value = "";
  document.querySelector("#appealSubmitModal").style.display = "flex";
}

function closeAppealSubmitModal() {
  appealOrderId = null;
  document.querySelector("#appealSubmitModal").style.display = "none";
}

async function submitCustomerAppeal() {
  const reason = document.querySelector("#appealReason").value.trim();
  if (!reason) {
    alert("请填写申诉原因");
    return;
  }
  if (!appealOrderId) return;
  try {
    await apiRequest("/api/customer/appeals", {
      method: "POST",
      body: JSON.stringify({ orderId: appealOrderId, reason }),
    });
    closeAppealSubmitModal();
    await loadCustomerData();
  } catch (err) {
    alert(err.message);
  }
}

document.querySelector("#loginForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const code = document.querySelector("#accessCodeInput").value.trim();
  const msg = document.querySelector("#loginMsg");
  try {
    await login(code);
    msg.textContent = "";
  } catch (err) {
    msg.textContent = err.message;
  }
});

document.querySelector("#logoutBtn").addEventListener("click", logout);
document.querySelector("#logoutBtnSide").addEventListener("click", logout);

const savedToken = sessionStorage.getItem("customerToken");
if (savedToken) {
  customerToken = savedToken;
  currentCustomer = sessionStorage.getItem("customerName") || "";
  showCustomerContent();
  loadCustomerData().catch(() => logout());
}
