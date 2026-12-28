import { Link, Route, Routes } from "react-router";
import { CreateOrderPage } from "./pages/CreateOrderPage.js";
import { OrderStatusPage } from "./pages/OrderStatusPage.js";
import { WalletPage } from "./pages/WalletPage.js";

export function App() {
  return (
    <div style={{ fontFamily: "system-ui, sans-serif", maxWidth: 720, margin: "0 auto", padding: 24 }}>
      <nav style={{ display: "flex", gap: 16, marginBottom: 24 }}>
        <Link to="/orders/new">Create order</Link>
        <Link to="/orders">Order status</Link>
        <Link to="/wallet">Wallet</Link>
      </nav>
      <Routes>
        <Route path="/" element={<CreateOrderPage />} />
        <Route path="/orders/new" element={<CreateOrderPage />} />
        <Route path="/orders" element={<OrderStatusPage />} />
        <Route path="/wallet" element={<WalletPage />} />
      </Routes>
    </div>
  );
}
