export type DemoRow = {
  id: number;
  customer: string;
  issuedOn: string;
  quantity: string;
  cents: number;
};

export const DEMO_ROWS: readonly DemoRow[] = [
  { id: 1, customer: "Cliente Alfa", issuedOn: "2026-01-15", quantity: "1", cents: 123456 },
  { id: 2, customer: "Cliente Beta", issuedOn: "2026-02-03", quantity: "2.5", cents: -4500 },
  { id: 3, customer: "Cliente Gamma", issuedOn: "2026-03-21", quantity: "10", cents: 0 },
  { id: 4, customer: "Cliente Delta", issuedOn: "2026-05-09", quantity: "0.125", cents: 98765432 },
  { id: 5, customer: "Cliente Epsilon", issuedOn: "2026-07-30", quantity: "1200", cents: 999 },
  { id: 6, customer: "Cliente Zeta", issuedOn: "2026-11-11", quantity: "3", cents: 25000 },
  { id: 7, customer: "Cliente Eta", issuedOn: "2026-12-31", quantity: "4", cents: 7500 },
];
