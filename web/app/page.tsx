"use client";

import { useEffect, useState } from "react";

type Batch = {
  id: string;
  restaurant_id: string;
  total_cost_inr: number;
  funding_status: string;
  created_at: string;
};

const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8081";

export default function Home() {
  const [batches, setBatches] = useState<Batch[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    fetch(`${API_URL}/api/batches/open`)
      .then((res) => {
        if (!res.ok) throw new Error(`API returned ${res.status}`);
        return res.json();
      })
      .then(setBatches)
      .catch((err) => setError(err.message));
  }, []);

  function handleFund(batch: Batch) {
    // Payment gateway integration is not wired up in this MVP: creating a
    // real Razorpay order requires a server-side endpoint holding the
    // secret key, plus the checkout.js script keyed to `NEXT_PUBLIC_RAZORPAY_KEY_ID`.
    // See internal/payments/razorpay.go for the webhook side that would
    // mark this batch funded once that checkout completes.
    alert(
      `Funding for batch ${batch.id} is not yet wired up.\n\n` +
        "Next step: add a POST /api/payments/razorpay/order endpoint that creates " +
        "a Razorpay order for this batch's total, then open Razorpay Checkout here " +
        "with the returned order_id."
    );
  }

  return (
    <main>
      <h1>Open Food Batches</h1>
      <p className="subtitle">
        Fund a batch to feed a group of protesters at Jantar Mantar. Each
        batch is delivered once it's fully funded.
      </p>

      {error && <p className="empty-state">Couldn&apos;t load batches: {error}</p>}
      {!error && batches === null && <p className="empty-state">Loading…</p>}
      {batches && batches.length === 0 && (
        <p className="empty-state">No open batches right now — check back soon.</p>
      )}

      {batches?.map((batch) => (
        <div className="batch-card" key={batch.id}>
          <div>
            <strong>Batch {batch.id.slice(0, 8)}</strong>
            <div className="batch-meta">
              ₹{batch.total_cost_inr} · {batch.funding_status}
            </div>
          </div>
          <button className="fund-button" onClick={() => handleFund(batch)}>
            Fund this batch
          </button>
        </div>
      ))}
    </main>
  );
}
