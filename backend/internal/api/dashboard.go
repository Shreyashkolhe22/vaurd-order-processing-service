package api

const dashboardHTML = `<!DOCTYPE html>
<html>
<head>
<title>Order Processing Service — Live Dashboard</title>
<meta charset="utf-8">
<style>
  body { font-family: -apple-system, Segoe UI, Arial, sans-serif; margin: 0; padding: 24px; background: #0f1115; color: #e6e6e6; }
  h1 { font-size: 20px; margin-bottom: 4px; }
  .sub { color: #8a8f98; font-size: 13px; margin-bottom: 20px; }
  .stats { display: flex; gap: 12px; margin-bottom: 20px; }
  .stat { background: #1a1d24; border: 1px solid #2a2e37; border-radius: 8px; padding: 12px 18px; }
  .stat .num { font-size: 24px; font-weight: 600; }
  .stat .label { font-size: 12px; color: #8a8f98; }
  table { width: 100%; border-collapse: collapse; font-size: 13px; }
  th { text-align: left; padding: 8px 10px; color: #8a8f98; font-weight: 500; border-bottom: 1px solid #2a2e37; position: sticky; top: 0; background: #0f1115; }
  td { padding: 8px 10px; border-bottom: 1px solid #1a1d24; }
  tr.flash { animation: flash 1.2s ease-out; }
  @keyframes flash { from { background: #2a3f2a; } to { background: transparent; } }
  .badge { padding: 2px 8px; border-radius: 10px; font-size: 11px; font-weight: 600; }
  .Received { background: #2a3550; color: #7fa8ff; }
  .Preparing { background: #4a3a1a; color: #ffb347; }
  .Complete { background: #1a4a2a; color: #4ade80; }
  .Cancelled { background: #4a1a1a; color: #ff6b6b; }
  #status { font-size: 12px; color: #8a8f98; }
  .controls { display: flex; align-items: center; gap: 10px; margin-bottom: 16px; }
  select, button { background: #1a1d24; color: #e6e6e6; border: 1px solid #2a2e37; border-radius: 6px; padding: 6px 10px; font-size: 13px; cursor: pointer; }
  button:disabled { opacity: 0.4; cursor: default; }
  #pageLabel { font-size: 13px; color: #8a8f98; }
</style>
</head>
<body>
  <h1>Order Processing Service</h1>
  <div class="sub">Live view of GET /orders — auto-refreshing every 2s &nbsp; | &nbsp; <span id="status">connecting...</span></div>
  <div class="stats">
    <div class="stat"><div class="num" id="totalCount">-</div><div class="label">Total Orders</div></div>
    <div class="stat"><div class="num" id="lastRefresh">-</div><div class="label">Last Refresh</div></div>
  </div>
  <div class="controls">
    <label for="statusFilter">Filter by status:</label>
    <select id="statusFilter" onchange="onFilterChange()">
      <option value="">All</option>
      <option value="Received">Received</option>
      <option value="Preparing">Preparing</option>
      <option value="Complete">Complete</option>
      <option value="Cancelled">Cancelled</option>
    </select>
    <button id="prevBtn" onclick="prevPage()">← Prev</button>
    <span id="pageLabel">Page 1</span>
    <button id="nextBtn" onclick="nextPage()">Next →</button>
  </div>
  <table>
    <thead>
      <tr><th>Order ID</th><th>Customer</th><th>Restaurant</th><th>Status</th><th>Items</th><th>Last Updated</th></tr>
    </thead>
    <tbody id="rows"></tbody>
  </table>

<script>
let previous = {};
const PAGE_SIZE = 10;
let currentOffset = 0;

function onFilterChange() {
  currentOffset = 0; // reset to page 1 whenever the filter changes
  refresh();
}
function nextPage() { currentOffset += PAGE_SIZE; refresh(); }
function prevPage() { currentOffset = Math.max(0, currentOffset - PAGE_SIZE); refresh(); }

async function refresh() {
  try {
    const status = document.getElementById('statusFilter').value;
    const url = '/orders?limit=' + PAGE_SIZE + '&offset=' + currentOffset + (status ? '&status=' + status : '');
    const res = await fetch(url);
    const data = await res.json();
    document.getElementById('status').textContent = 'connected';
    document.getElementById('totalCount').textContent = data.pagination.total;
    document.getElementById('lastRefresh').textContent = new Date().toLocaleTimeString();

    const totalPages = Math.max(1, Math.ceil(data.pagination.total / PAGE_SIZE));
    const currentPage = Math.floor(currentOffset / PAGE_SIZE) + 1;
    document.getElementById('pageLabel').textContent = 'Page ' + currentPage + ' of ' + totalPages;
    document.getElementById('prevBtn').disabled = currentOffset === 0;
    document.getElementById('nextBtn').disabled = currentOffset + PAGE_SIZE >= data.pagination.total;

    const tbody = document.getElementById('rows');
    tbody.innerHTML = '';
    for (const o of data.orders) {
      const changed = previous[o.orderId] && previous[o.orderId] !== o.lastUpdated;
      const tr = document.createElement('tr');
      if (changed) tr.className = 'flash';
      const itemsStr = o.items.map(i => i.itemId + ' x' + i.qty).join(', ');
      tr.innerHTML = '<td>' + o.orderId + '</td><td>' + o.customerId + '</td><td>' + o.restaurantId +
        '</td><td><span class="badge ' + o.status + '">' + o.status + '</span></td><td>' + itemsStr +
        '</td><td>' + new Date(o.lastUpdated).toLocaleTimeString() + '</td>';
      tbody.appendChild(tr);
      previous[o.orderId] = o.lastUpdated;
    }
  } catch (e) {
    document.getElementById('status').textContent = 'disconnected — retrying...';
  }
}

refresh();
setInterval(refresh, 2000);
</script>
</body>
</html>`
