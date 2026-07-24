"use client";

import { useEffect, useState } from "react";

type Batch = {
  id: string;
  restaurant_id: string;
  total_cost_inr: number;
  funding_status: string;
  created_at: string;
};

type DispatchForm = { deliveryPoint: string; etaMinutes: string };

const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8081";
const TOKEN_KEY = "food_aid_admin_token";

export default function AdminPage() {
  const [token, setToken] = useState<string | null>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    setToken(sessionStorage.getItem(TOKEN_KEY));
    setReady(true);
  }, []);

  function handleLogin(newToken: string) {
    sessionStorage.setItem(TOKEN_KEY, newToken);
    setToken(newToken);
  }

  function handleLogout() {
    sessionStorage.removeItem(TOKEN_KEY);
    setToken(null);
  }

  if (!ready) return null;

  return (
    <main>
      <h1>Organizer Dashboard</h1>
      {token ? (
        <>
          <p className="subtitle">
            <button className="fund-button" onClick={handleLogout}>
              Log out
            </button>
          </p>
          <FundedBatches token={token} onUnauthorized={handleLogout} />
        </>
      ) : (
        <LoginForm onLogin={handleLogin} />
      )}
    </main>
  );
}

function LoginForm({ onLogin }: { onLogin: (token: string) => void }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      const res = await fetch(`${API_URL}/api/admin/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username, password }),
      });
      if (!res.ok) {
        throw new Error("Invalid username or password.");
      }
      const data = await res.json();
      onLogin(data.token);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Login failed.");
    } finally {
      setLoading(false);
    }
  }

  return (
    <form onSubmit={handleSubmit} style={{ display: "flex", flexDirection: "column", gap: "0.75rem", maxWidth: 320 }}>
      <p className="subtitle">
        Accounts are created out-of-band by whoever runs the backend
        (<code>go run ./cmd/admin-seed</code>) — there is no self-signup.
      </p>
      <input
        placeholder="Username"
        value={username}
        onChange={(e) => setUsername(e.target.value)}
        required
      />
      <input
        type="password"
        placeholder="Password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        required
      />
      {error && <p style={{ color: "#b91c1c" }}>{error}</p>}
      <button className="fund-button" type="submit" disabled={loading}>
        {loading ? "Signing in…" : "Sign in"}
      </button>
    </form>
  );
}

function FundedBatches({ token, onUnauthorized }: { token: string; onUnauthorized: () => void }) {
  const [batches, setBatches] = useState<Batch[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [forms, setForms] = useState<Record<string, DispatchForm>>({});
  const [dispatched, setDispatched] = useState<Set<string>>(new Set());
  const [submitting, setSubmitting] = useState<string | null>(null);

  useEffect(() => {
    fetch(`${API_URL}/api/admin/batches/funded`, {
      headers: { Authorization: `Bearer ${token}` },
    })
      .then((res) => {
        if (res.status === 401) {
          onUnauthorized();
          throw new Error("Session expired, please log in again.");
        }
        if (!res.ok) throw new Error(`API returned ${res.status}`);
        return res.json();
      })
      .then(setBatches)
      .catch((err) => setError(err.message));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token]);

  function updateForm(batchId: string, patch: Partial<DispatchForm>) {
    setForms((prev) => {
      const current = prev[batchId] ?? { deliveryPoint: "", etaMinutes: "" };
      return { ...prev, [batchId]: { ...current, ...patch } };
    });
  }

  async function handleDispatch(batch: Batch) {
    const form = forms[batch.id];
    if (!form?.deliveryPoint || !form?.etaMinutes) {
      alert("Enter a delivery point and ETA before dispatching.");
      return;
    }

    setSubmitting(batch.id);
    try {
      const res = await fetch(`${API_URL}/api/admin/batches/dispatch`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({
          batch_id: batch.id,
          delivery_point: form.deliveryPoint,
          eta_minutes: Number(form.etaMinutes),
        }),
      });
      if (res.status === 401) {
        onUnauthorized();
        return;
      }
      if (!res.ok) {
        throw new Error(`Dispatch failed (${res.status})`);
      }
      setDispatched((prev) => new Set(prev).add(batch.id));
    } catch (err) {
      alert(err instanceof Error ? err.message : "Dispatch failed.");
    } finally {
      setSubmitting(null);
    }
  }

  if (error) return <p className="empty-state">{error}</p>;
  if (batches === null) return <p className="empty-state">Loading…</p>;
  if (batches.length === 0) return <p className="empty-state">No funded batches waiting on dispatch.</p>;

  return (
    <>
      {batches.map((batch) => {
        const form = forms[batch.id] ?? { deliveryPoint: "", etaMinutes: "" };
        const isDispatched = dispatched.has(batch.id);
        return (
          <div className="batch-card" key={batch.id} style={{ flexDirection: "column", alignItems: "stretch", gap: "0.5rem" }}>
            <div>
              <strong>Batch {batch.id.slice(0, 8)}</strong>
              <div className="batch-meta">₹{batch.total_cost_inr} · funded, awaiting dispatch</div>
            </div>
            {isDispatched ? (
              <p className="batch-meta">Dispatched — protesters have been notified.</p>
            ) : (
              <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
                <input
                  placeholder="Delivery point (e.g. Main Police Barricade, Sansad Marg)"
                  value={form.deliveryPoint}
                  onChange={(e) => updateForm(batch.id, { deliveryPoint: e.target.value })}
                  style={{ flex: 1, minWidth: 220 }}
                />
                <input
                  type="number"
                  placeholder="ETA (minutes)"
                  value={form.etaMinutes}
                  onChange={(e) => updateForm(batch.id, { etaMinutes: e.target.value })}
                  style={{ width: 120 }}
                />
                <button
                  className="fund-button"
                  disabled={submitting === batch.id}
                  onClick={() => handleDispatch(batch)}
                >
                  {submitting === batch.id ? "Dispatching…" : "Dispatch"}
                </button>
              </div>
            )}
          </div>
        );
      })}
    </>
  );
}
