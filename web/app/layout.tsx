import "./globals.css";
import type { ReactNode } from "react";

export const metadata = {
  title: "Food Aid Dashboard",
  description: "Fund open food batches for protesters at Jantar Mantar",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
