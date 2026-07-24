// Thin wrapper around Razorpay's Checkout.js. Loads the script once, then
// opens the payment modal against an order created server-side (which is
// where the secret key lives) — this file never sees anything but the
// public key id.
declare global {
  interface Window {
    Razorpay?: new (options: RazorpayOptions) => { open(): void };
  }
}

type RazorpayOptions = {
  key: string;
  amount: number;
  currency: string;
  order_id: string;
  name: string;
  description: string;
  handler: (response: { razorpay_payment_id: string }) => void;
  modal?: { ondismiss?: () => void };
};

const SCRIPT_SRC = "https://checkout.razorpay.com/v1/checkout.js";

function loadScript(): Promise<void> {
  return new Promise((resolve, reject) => {
    if (window.Razorpay) {
      resolve();
      return;
    }
    const existing = document.querySelector(`script[src="${SCRIPT_SRC}"]`);
    if (existing) {
      existing.addEventListener("load", () => resolve());
      existing.addEventListener("error", () => reject(new Error("failed to load Razorpay checkout script")));
      return;
    }
    const script = document.createElement("script");
    script.src = SCRIPT_SRC;
    script.onload = () => resolve();
    script.onerror = () => reject(new Error("failed to load Razorpay checkout script"));
    document.body.appendChild(script);
  });
}

export async function openRazorpayCheckout(options: {
  keyId: string;
  orderId: string;
  amount: number;
  currency: string;
  description: string;
  onSuccess: () => void;
  onDismiss?: () => void;
}) {
  await loadScript();
  if (!window.Razorpay) {
    throw new Error("Razorpay checkout script did not initialize");
  }

  const rzp = new window.Razorpay({
    key: options.keyId,
    amount: options.amount,
    currency: options.currency,
    order_id: options.orderId,
    name: "Food Aid at Jantar Mantar",
    description: options.description,
    handler: () => options.onSuccess(),
    modal: { ondismiss: options.onDismiss },
  });
  rzp.open();
}
