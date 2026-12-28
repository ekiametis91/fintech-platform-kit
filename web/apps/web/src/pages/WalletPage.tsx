import { useState } from "react";
import {
  useOpenWalletMutation,
  useDepositMutation,
  useWithdrawMutation,
  useTransferMutation,
  useWalletStatementLazyQuery,
  useSearchTransactionsLazyQuery,
  type OpenWalletMutation,
} from "../generated/graphql.js";
import { formatMoney } from "../money.js";

type WalletSummary = OpenWalletMutation["openWallet"];

export function WalletPage() {
  const [ownerId, setOwnerId] = useState("customer-1");
  const [currency, setCurrency] = useState("BRL");
  const [walletId, setWalletId] = useState("");
  const [amountCents, setAmountCents] = useState(1000);
  const [toWalletId, setToWalletId] = useState("");

  // Tracked explicitly, not derived from "whichever mutation hook has
  // data" — three separate hooks each keep their own last result, so a
  // fixed precedence between them (e.g. deposit ?? withdraw ?? open)
  // would keep showing a stale deposit result forever after the first
  // deposit, even once a later withdraw actually changed the balance.
  const [lastWallet, setLastWallet] = useState<WalletSummary | null>(null);
  const [lastError, setLastError] = useState<string | null>(null);

  const [openWallet, openWalletState] = useOpenWalletMutation({
    onCompleted: (data) => {
      setLastWallet(data.openWallet);
      setLastError(null);
    },
    onError: (err) => setLastError(err.message),
  });
  const [deposit, depositState] = useDepositMutation({
    onCompleted: (data) => {
      setLastWallet(data.deposit);
      setLastError(null);
    },
    onError: (err) => setLastError(err.message),
  });
  const [withdraw, withdrawState] = useWithdrawMutation({
    onCompleted: (data) => {
      setLastWallet(data.withdraw);
      setLastError(null);
    },
    onError: (err) => setLastError(err.message),
  });
  const [transfer, transferState] = useTransferMutation({
    onError: (err) => setLastError(err.message),
  });
  const [fetchStatement, statementState] = useWalletStatementLazyQuery();
  const [fetchTransactions, transactionsState] = useSearchTransactionsLazyQuery();

  async function handleOpenWallet() {
    try {
      const { data } = await openWallet({ variables: { input: { ownerId, currency } } });
      if (data?.openWallet.id) setWalletId(data.openWallet.id);
    } catch {
      // surfaced through onError/lastError above
    }
  }

  // The mutate() call's own promise rejects on a GraphQL error even
  // though onError (above) already updates lastError — fire-and-forget
  // onClick handlers below silence that promise instead of leaving an
  // unhandled rejection.
  function ignore() {
    /* onError already handled it */
  }

  return (
    <section>
      <h1>Wallet</h1>

      <fieldset style={{ marginBottom: 16 }}>
        <legend>Open a wallet</legend>
        <label>
          Owner id <input value={ownerId} onChange={(e) => setOwnerId(e.target.value)} />
        </label>{" "}
        <label>
          Currency <input value={currency} onChange={(e) => setCurrency(e.target.value)} style={{ width: 60 }} />
        </label>{" "}
        <button onClick={handleOpenWallet} disabled={openWalletState.loading}>
          Open wallet
        </button>
      </fieldset>

      <fieldset style={{ marginBottom: 16 }}>
        <legend>Operate on a wallet</legend>
        <label>
          Wallet id <input value={walletId} onChange={(e) => setWalletId(e.target.value)} />
        </label>{" "}
        <label>
          Amount (cents)
          <input type="number" value={amountCents} onChange={(e) => setAmountCents(Number(e.target.value))} />
        </label>
        <div style={{ marginTop: 8, display: "flex", gap: 8 }}>
          <button
            disabled={!walletId || depositState.loading}
            onClick={() =>
              deposit({
                variables: { input: { idempotencyKey: crypto.randomUUID(), walletId, amountCents, currency } },
              }).catch(ignore)
            }
          >
            Deposit
          </button>
          <button
            disabled={!walletId || withdrawState.loading}
            onClick={() =>
              withdraw({
                variables: { input: { idempotencyKey: crypto.randomUUID(), walletId, amountCents, currency } },
              }).catch(ignore)
            }
          >
            Withdraw
          </button>
        </div>
        <div style={{ marginTop: 8 }}>
          <label>
            Transfer to wallet id <input value={toWalletId} onChange={(e) => setToWalletId(e.target.value)} />
          </label>{" "}
          <button
            disabled={!walletId || !toWalletId || transferState.loading}
            onClick={() =>
              transfer({
                variables: {
                  input: { idempotencyKey: crypto.randomUUID(), fromWalletId: walletId, toWalletId, amountCents, currency },
                },
              }).catch(ignore)
            }
          >
            Transfer
          </button>
          {transferState.data?.transfer && <p>Transfer confirmed — wallet.v1.TransferResponse carries no balances, re-read the statement below.</p>}
        </div>
      </fieldset>

      {lastError && <p role="alert">Failed: {lastError}</p>}
      {lastWallet && (
        <p>
          Wallet <strong>{lastWallet.id}</strong> balance: {formatMoney(lastWallet.balance)} (version{" "}
          {lastWallet.version})
        </p>
      )}

      <fieldset>
        <legend>Read the ledger (not the same read either way — ADR 0008)</legend>
        <div style={{ display: "flex", gap: 8 }}>
          <button disabled={!walletId} onClick={() => fetchStatement({ variables: { walletId } })}>
            Statement (strongly consistent)
          </button>
          <button disabled={!walletId} onClick={() => fetchTransactions({ variables: { walletId } })}>
            Transactions (CQRS projection, eventually consistent)
          </button>
        </div>

        {statementState.data && (
          <div>
            <h3>Statement</h3>
            <ul>
              {statementState.data.walletStatement.map((entry) => (
                <li key={entry.id}>
                  {entry.direction} {formatMoney(entry.amount)} — {entry.description}
                </li>
              ))}
            </ul>
          </div>
        )}

        {transactionsState.data && (
          <div>
            <h3>Transactions</h3>
            <ul>
              {transactionsState.data.searchTransactions.map((tx) => (
                <li key={tx.entryId}>
                  {tx.direction} {formatMoney(tx.amount)} — {tx.description}
                </li>
              ))}
            </ul>
          </div>
        )}
      </fieldset>
    </section>
  );
}
