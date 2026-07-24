"use client";

import { useEffect, useState } from "react";
import { openRazorpayCheckout } from "@/lib/razorpay";

type Batch = {
  id: string;
  restaurant_id: string;
  total_cost_inr: number;
  funding_status: string;
  created_at: string;
};

type CreateOrderResponse = {
  order_id: string;
  amount: number;
  currency: string;
  key_id: string;
  batch_id: string;
};

const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8081";

export default function Home() {
  const [batches, setBatches] = useState<Batch[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [fundingBatchId, setFundingBatchId] = useState<string | null>(null);
  const [thankYouBatchId, setThankYouBatchId] = useState<string | null>(null);

  useEffect(() => {
    fetch(`${API_URL}/api/batches/open`)
      .then((res) => {
        if (!res.ok) throw new Error(`API returned ${res.status}`);
        return res.json();
      })
      .then(setBatches)
      .catch((err) => setError(err.message));
  }, []);

  async function handleFund(batch: Batch) {
    setFundingBatchId(batch.id);
    try {
      const res = await fetch(`${API_URL}/api/payments/order`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ batch_id: batch.id }),
      });
      if (!res.ok) {
        throw new Error(
          res.status === 502
            ? "Payments aren't configured on the server yet."
            : `Could not start payment (${res.status})`
        );
      }
      const order: CreateOrderResponse = await res.json();

      await openRazorpayCheckout({
        keyId: order.key_id,
        orderId: order.order_id,
        amount: order.amount,
        currency: order.currency,
        description: `Batch ${batch.id.slice(0, 8)} · ₹${batch.total_cost_inr}`,
        onSuccess: () => setThankYouBatchId(batch.id),
        onDismiss: () => setFundingBatchId(null),
      });
    } catch (err) {
      alert(err instanceof Error ? err.message : "Something went wrong starting the payment.");
    } finally {
      setFundingBatchId(null);
    }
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
            {thankYouBatchId === batch.id && (
              <div className="batch-meta">
                Payment received — this batch will show as funded shortly.
              </div>
            )}
          </div>
          <button
            className="fund-button"
            disabled={fundingBatchId === batch.id}
            onClick={() => handleFund(batch)}
          >
            {fundingBatchId === batch.id ? "Opening…" : "Fund this batch"}
          </button>
        </div>
      ))}
    </main>
  );
}
