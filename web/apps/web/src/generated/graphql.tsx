import { gql } from '@apollo/client';
import * as Apollo from '@apollo/client';
const defaultOptions = {} as const;
/** Internal type. DO NOT USE DIRECTLY. */
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };
/** Internal type. DO NOT USE DIRECTLY. */
export type Incremental<T> = T | { [P in keyof T]?: P extends ' $fragmentName' | '__typename' ? T[P] : never };
export type CreateOrderInput = {
  customerId: string;
  idempotencyKey: string;
  items: Array<OrderItemInput>;
  walletId?: string | null | undefined;
};

export type DepositInput = {
  amountCents: number;
  currency: string;
  idempotencyKey: string;
  walletId: string;
};

export type LedgerDirection =
  | 'CREDIT'
  | 'DEBIT';

export type OpenWalletInput = {
  currency: string;
  ownerId: string;
};

export type OrderItemInput = {
  currency: string;
  quantity: number;
  sku: string;
  unitPriceCents: number;
};

export type OrderStatus =
  | 'CONFIRMED'
  | 'FAILED'
  | 'PENDING';

export type TransferInput = {
  amountCents: number;
  currency: string;
  fromWalletId: string;
  idempotencyKey: string;
  toWalletId: string;
};

export type WithdrawInput = {
  amountCents: number;
  currency: string;
  idempotencyKey: string;
  walletId: string;
};

export type CreateOrderMutationVariables = Exact<{
  input: CreateOrderInput;
}>;


export type CreateOrderMutation = { createOrder: { id: string, customerId: string, walletId: string | null, status: OrderStatus, total: { cents: number, currency: string } } };

export type OrdersByIdsQueryVariables = Exact<{
  ids: Array<string>;
}>;


export type OrdersByIdsQuery = { orders: Array<{ id: string, customerId: string, walletId: string | null, status: OrderStatus, total: { cents: number, currency: string } } | null> };

export type OpenWalletMutationVariables = Exact<{
  input: OpenWalletInput;
}>;


export type OpenWalletMutation = { openWallet: { id: string, ownerId: string, version: number, balance: { cents: number, currency: string } } };

export type DepositMutationVariables = Exact<{
  input: DepositInput;
}>;


export type DepositMutation = { deposit: { id: string, ownerId: string, version: number, balance: { cents: number, currency: string } } };

export type WithdrawMutationVariables = Exact<{
  input: WithdrawInput;
}>;


export type WithdrawMutation = { withdraw: { id: string, ownerId: string, version: number, balance: { cents: number, currency: string } } };

export type TransferMutationVariables = Exact<{
  input: TransferInput;
}>;


export type TransferMutation = { transfer: boolean };

export type WalletStatementQueryVariables = Exact<{
  walletId: string;
}>;


export type WalletStatementQuery = { walletStatement: Array<{ id: string, direction: LedgerDirection, referenceId: string, description: string, amount: { cents: number, currency: string } }> };

export type SearchTransactionsQueryVariables = Exact<{
  walletId?: string | null | undefined;
  direction?: LedgerDirection | null | undefined;
  referenceId?: string | null | undefined;
}>;


export type SearchTransactionsQuery = { searchTransactions: Array<{ entryId: string, walletId: string, direction: LedgerDirection, referenceId: string, description: string, amount: { cents: number, currency: string } }> };


export const CreateOrderDocument = gql`
    mutation CreateOrder($input: CreateOrderInput!) {
  createOrder(input: $input) {
    id
    customerId
    walletId
    status
    total {
      cents
      currency
    }
  }
}
    `;
export type CreateOrderMutationFn = Apollo.MutationFunction<CreateOrderMutation, CreateOrderMutationVariables>;

/**
 * __useCreateOrderMutation__
 *
 * To run a mutation, you first call `useCreateOrderMutation` within a React component and pass it any options that fit your needs.
 * When your component renders, `useCreateOrderMutation` returns a tuple that includes:
 * - A mutate function that you can call at any time to execute the mutation
 * - An object with fields that represent the current status of the mutation's execution
 *
 * @param baseOptions options that will be passed into the mutation, supported options are listed on: https://www.apollographql.com/docs/react/api/react-hooks/#options-2;
 *
 * @example
 * const [createOrderMutation, { data, loading, error }] = useCreateOrderMutation({
 *   variables: {
 *      input: // value for 'input'
 *   },
 * });
 */
export function useCreateOrderMutation(baseOptions?: Apollo.MutationHookOptions<CreateOrderMutation, CreateOrderMutationVariables>) {
        const options = {...defaultOptions, ...baseOptions}
        return Apollo.useMutation<CreateOrderMutation, CreateOrderMutationVariables>(CreateOrderDocument, options);
      }
export type CreateOrderMutationHookResult = ReturnType<typeof useCreateOrderMutation>;
export type CreateOrderMutationResult = Apollo.MutationResult<CreateOrderMutation>;
export type CreateOrderMutationOptions = Apollo.BaseMutationOptions<CreateOrderMutation, CreateOrderMutationVariables>;
export const OrdersByIdsDocument = gql`
    query OrdersByIds($ids: [ID!]!) {
  orders(ids: $ids) {
    id
    customerId
    walletId
    status
    total {
      cents
      currency
    }
  }
}
    `;

/**
 * __useOrdersByIdsQuery__
 *
 * To run a query within a React component, call `useOrdersByIdsQuery` and pass it any options that fit your needs.
 * When your component renders, `useOrdersByIdsQuery` returns an object from Apollo Client that contains loading, error, and data properties
 * you can use to render your UI.
 *
 * @param baseOptions options that will be passed into the query, supported options are listed on: https://www.apollographql.com/docs/react/api/react-hooks/#options;
 *
 * @example
 * const { data, loading, error } = useOrdersByIdsQuery({
 *   variables: {
 *      ids: // value for 'ids'
 *   },
 * });
 */
export function useOrdersByIdsQuery(baseOptions: Apollo.QueryHookOptions<OrdersByIdsQuery, OrdersByIdsQueryVariables> & ({ variables: OrdersByIdsQueryVariables; skip?: boolean; } | { skip: boolean; }) ) {
        const options = {...defaultOptions, ...baseOptions}
        return Apollo.useQuery<OrdersByIdsQuery, OrdersByIdsQueryVariables>(OrdersByIdsDocument, options);
      }
export function useOrdersByIdsLazyQuery(baseOptions?: Apollo.LazyQueryHookOptions<OrdersByIdsQuery, OrdersByIdsQueryVariables>) {
          const options = {...defaultOptions, ...baseOptions}
          return Apollo.useLazyQuery<OrdersByIdsQuery, OrdersByIdsQueryVariables>(OrdersByIdsDocument, options);
        }
// @ts-ignore
export function useOrdersByIdsSuspenseQuery(baseOptions?: Apollo.SuspenseQueryHookOptions<OrdersByIdsQuery, OrdersByIdsQueryVariables>): Apollo.UseSuspenseQueryResult<OrdersByIdsQuery, OrdersByIdsQueryVariables>;
export function useOrdersByIdsSuspenseQuery(baseOptions?: Apollo.SkipToken | Apollo.SuspenseQueryHookOptions<OrdersByIdsQuery, OrdersByIdsQueryVariables>): Apollo.UseSuspenseQueryResult<OrdersByIdsQuery | undefined, OrdersByIdsQueryVariables>;
export function useOrdersByIdsSuspenseQuery(baseOptions?: Apollo.SkipToken | Apollo.SuspenseQueryHookOptions<OrdersByIdsQuery, OrdersByIdsQueryVariables>) {
          const options = baseOptions === Apollo.skipToken ? baseOptions : {...defaultOptions, ...baseOptions}
          return Apollo.useSuspenseQuery<OrdersByIdsQuery, OrdersByIdsQueryVariables>(OrdersByIdsDocument, options);
        }
export type OrdersByIdsQueryHookResult = ReturnType<typeof useOrdersByIdsQuery>;
export type OrdersByIdsLazyQueryHookResult = ReturnType<typeof useOrdersByIdsLazyQuery>;
export type OrdersByIdsSuspenseQueryHookResult = ReturnType<typeof useOrdersByIdsSuspenseQuery>;
export type OrdersByIdsQueryResult = Apollo.QueryResult<OrdersByIdsQuery, OrdersByIdsQueryVariables>;
export const OpenWalletDocument = gql`
    mutation OpenWallet($input: OpenWalletInput!) {
  openWallet(input: $input) {
    id
    ownerId
    balance {
      cents
      currency
    }
    version
  }
}
    `;
export type OpenWalletMutationFn = Apollo.MutationFunction<OpenWalletMutation, OpenWalletMutationVariables>;

/**
 * __useOpenWalletMutation__
 *
 * To run a mutation, you first call `useOpenWalletMutation` within a React component and pass it any options that fit your needs.
 * When your component renders, `useOpenWalletMutation` returns a tuple that includes:
 * - A mutate function that you can call at any time to execute the mutation
 * - An object with fields that represent the current status of the mutation's execution
 *
 * @param baseOptions options that will be passed into the mutation, supported options are listed on: https://www.apollographql.com/docs/react/api/react-hooks/#options-2;
 *
 * @example
 * const [openWalletMutation, { data, loading, error }] = useOpenWalletMutation({
 *   variables: {
 *      input: // value for 'input'
 *   },
 * });
 */
export function useOpenWalletMutation(baseOptions?: Apollo.MutationHookOptions<OpenWalletMutation, OpenWalletMutationVariables>) {
        const options = {...defaultOptions, ...baseOptions}
        return Apollo.useMutation<OpenWalletMutation, OpenWalletMutationVariables>(OpenWalletDocument, options);
      }
export type OpenWalletMutationHookResult = ReturnType<typeof useOpenWalletMutation>;
export type OpenWalletMutationResult = Apollo.MutationResult<OpenWalletMutation>;
export type OpenWalletMutationOptions = Apollo.BaseMutationOptions<OpenWalletMutation, OpenWalletMutationVariables>;
export const DepositDocument = gql`
    mutation Deposit($input: DepositInput!) {
  deposit(input: $input) {
    id
    ownerId
    balance {
      cents
      currency
    }
    version
  }
}
    `;
export type DepositMutationFn = Apollo.MutationFunction<DepositMutation, DepositMutationVariables>;

/**
 * __useDepositMutation__
 *
 * To run a mutation, you first call `useDepositMutation` within a React component and pass it any options that fit your needs.
 * When your component renders, `useDepositMutation` returns a tuple that includes:
 * - A mutate function that you can call at any time to execute the mutation
 * - An object with fields that represent the current status of the mutation's execution
 *
 * @param baseOptions options that will be passed into the mutation, supported options are listed on: https://www.apollographql.com/docs/react/api/react-hooks/#options-2;
 *
 * @example
 * const [depositMutation, { data, loading, error }] = useDepositMutation({
 *   variables: {
 *      input: // value for 'input'
 *   },
 * });
 */
export function useDepositMutation(baseOptions?: Apollo.MutationHookOptions<DepositMutation, DepositMutationVariables>) {
        const options = {...defaultOptions, ...baseOptions}
        return Apollo.useMutation<DepositMutation, DepositMutationVariables>(DepositDocument, options);
      }
export type DepositMutationHookResult = ReturnType<typeof useDepositMutation>;
export type DepositMutationResult = Apollo.MutationResult<DepositMutation>;
export type DepositMutationOptions = Apollo.BaseMutationOptions<DepositMutation, DepositMutationVariables>;
export const WithdrawDocument = gql`
    mutation Withdraw($input: WithdrawInput!) {
  withdraw(input: $input) {
    id
    ownerId
    balance {
      cents
      currency
    }
    version
  }
}
    `;
export type WithdrawMutationFn = Apollo.MutationFunction<WithdrawMutation, WithdrawMutationVariables>;

/**
 * __useWithdrawMutation__
 *
 * To run a mutation, you first call `useWithdrawMutation` within a React component and pass it any options that fit your needs.
 * When your component renders, `useWithdrawMutation` returns a tuple that includes:
 * - A mutate function that you can call at any time to execute the mutation
 * - An object with fields that represent the current status of the mutation's execution
 *
 * @param baseOptions options that will be passed into the mutation, supported options are listed on: https://www.apollographql.com/docs/react/api/react-hooks/#options-2;
 *
 * @example
 * const [withdrawMutation, { data, loading, error }] = useWithdrawMutation({
 *   variables: {
 *      input: // value for 'input'
 *   },
 * });
 */
export function useWithdrawMutation(baseOptions?: Apollo.MutationHookOptions<WithdrawMutation, WithdrawMutationVariables>) {
        const options = {...defaultOptions, ...baseOptions}
        return Apollo.useMutation<WithdrawMutation, WithdrawMutationVariables>(WithdrawDocument, options);
      }
export type WithdrawMutationHookResult = ReturnType<typeof useWithdrawMutation>;
export type WithdrawMutationResult = Apollo.MutationResult<WithdrawMutation>;
export type WithdrawMutationOptions = Apollo.BaseMutationOptions<WithdrawMutation, WithdrawMutationVariables>;
export const TransferDocument = gql`
    mutation Transfer($input: TransferInput!) {
  transfer(input: $input)
}
    `;
export type TransferMutationFn = Apollo.MutationFunction<TransferMutation, TransferMutationVariables>;

/**
 * __useTransferMutation__
 *
 * To run a mutation, you first call `useTransferMutation` within a React component and pass it any options that fit your needs.
 * When your component renders, `useTransferMutation` returns a tuple that includes:
 * - A mutate function that you can call at any time to execute the mutation
 * - An object with fields that represent the current status of the mutation's execution
 *
 * @param baseOptions options that will be passed into the mutation, supported options are listed on: https://www.apollographql.com/docs/react/api/react-hooks/#options-2;
 *
 * @example
 * const [transferMutation, { data, loading, error }] = useTransferMutation({
 *   variables: {
 *      input: // value for 'input'
 *   },
 * });
 */
export function useTransferMutation(baseOptions?: Apollo.MutationHookOptions<TransferMutation, TransferMutationVariables>) {
        const options = {...defaultOptions, ...baseOptions}
        return Apollo.useMutation<TransferMutation, TransferMutationVariables>(TransferDocument, options);
      }
export type TransferMutationHookResult = ReturnType<typeof useTransferMutation>;
export type TransferMutationResult = Apollo.MutationResult<TransferMutation>;
export type TransferMutationOptions = Apollo.BaseMutationOptions<TransferMutation, TransferMutationVariables>;
export const WalletStatementDocument = gql`
    query WalletStatement($walletId: ID!) {
  walletStatement(walletId: $walletId) {
    id
    direction
    amount {
      cents
      currency
    }
    referenceId
    description
  }
}
    `;

/**
 * __useWalletStatementQuery__
 *
 * To run a query within a React component, call `useWalletStatementQuery` and pass it any options that fit your needs.
 * When your component renders, `useWalletStatementQuery` returns an object from Apollo Client that contains loading, error, and data properties
 * you can use to render your UI.
 *
 * @param baseOptions options that will be passed into the query, supported options are listed on: https://www.apollographql.com/docs/react/api/react-hooks/#options;
 *
 * @example
 * const { data, loading, error } = useWalletStatementQuery({
 *   variables: {
 *      walletId: // value for 'walletId'
 *   },
 * });
 */
export function useWalletStatementQuery(baseOptions: Apollo.QueryHookOptions<WalletStatementQuery, WalletStatementQueryVariables> & ({ variables: WalletStatementQueryVariables; skip?: boolean; } | { skip: boolean; }) ) {
        const options = {...defaultOptions, ...baseOptions}
        return Apollo.useQuery<WalletStatementQuery, WalletStatementQueryVariables>(WalletStatementDocument, options);
      }
export function useWalletStatementLazyQuery(baseOptions?: Apollo.LazyQueryHookOptions<WalletStatementQuery, WalletStatementQueryVariables>) {
          const options = {...defaultOptions, ...baseOptions}
          return Apollo.useLazyQuery<WalletStatementQuery, WalletStatementQueryVariables>(WalletStatementDocument, options);
        }
// @ts-ignore
export function useWalletStatementSuspenseQuery(baseOptions?: Apollo.SuspenseQueryHookOptions<WalletStatementQuery, WalletStatementQueryVariables>): Apollo.UseSuspenseQueryResult<WalletStatementQuery, WalletStatementQueryVariables>;
export function useWalletStatementSuspenseQuery(baseOptions?: Apollo.SkipToken | Apollo.SuspenseQueryHookOptions<WalletStatementQuery, WalletStatementQueryVariables>): Apollo.UseSuspenseQueryResult<WalletStatementQuery | undefined, WalletStatementQueryVariables>;
export function useWalletStatementSuspenseQuery(baseOptions?: Apollo.SkipToken | Apollo.SuspenseQueryHookOptions<WalletStatementQuery, WalletStatementQueryVariables>) {
          const options = baseOptions === Apollo.skipToken ? baseOptions : {...defaultOptions, ...baseOptions}
          return Apollo.useSuspenseQuery<WalletStatementQuery, WalletStatementQueryVariables>(WalletStatementDocument, options);
        }
export type WalletStatementQueryHookResult = ReturnType<typeof useWalletStatementQuery>;
export type WalletStatementLazyQueryHookResult = ReturnType<typeof useWalletStatementLazyQuery>;
export type WalletStatementSuspenseQueryHookResult = ReturnType<typeof useWalletStatementSuspenseQuery>;
export type WalletStatementQueryResult = Apollo.QueryResult<WalletStatementQuery, WalletStatementQueryVariables>;
export const SearchTransactionsDocument = gql`
    query SearchTransactions($walletId: ID, $direction: LedgerDirection, $referenceId: String) {
  searchTransactions(
    walletId: $walletId
    direction: $direction
    referenceId: $referenceId
  ) {
    entryId
    walletId
    direction
    amount {
      cents
      currency
    }
    referenceId
    description
  }
}
    `;

/**
 * __useSearchTransactionsQuery__
 *
 * To run a query within a React component, call `useSearchTransactionsQuery` and pass it any options that fit your needs.
 * When your component renders, `useSearchTransactionsQuery` returns an object from Apollo Client that contains loading, error, and data properties
 * you can use to render your UI.
 *
 * @param baseOptions options that will be passed into the query, supported options are listed on: https://www.apollographql.com/docs/react/api/react-hooks/#options;
 *
 * @example
 * const { data, loading, error } = useSearchTransactionsQuery({
 *   variables: {
 *      walletId: // value for 'walletId'
 *      direction: // value for 'direction'
 *      referenceId: // value for 'referenceId'
 *   },
 * });
 */
export function useSearchTransactionsQuery(baseOptions?: Apollo.QueryHookOptions<SearchTransactionsQuery, SearchTransactionsQueryVariables>) {
        const options = {...defaultOptions, ...baseOptions}
        return Apollo.useQuery<SearchTransactionsQuery, SearchTransactionsQueryVariables>(SearchTransactionsDocument, options);
      }
export function useSearchTransactionsLazyQuery(baseOptions?: Apollo.LazyQueryHookOptions<SearchTransactionsQuery, SearchTransactionsQueryVariables>) {
          const options = {...defaultOptions, ...baseOptions}
          return Apollo.useLazyQuery<SearchTransactionsQuery, SearchTransactionsQueryVariables>(SearchTransactionsDocument, options);
        }
// @ts-ignore
export function useSearchTransactionsSuspenseQuery(baseOptions?: Apollo.SuspenseQueryHookOptions<SearchTransactionsQuery, SearchTransactionsQueryVariables>): Apollo.UseSuspenseQueryResult<SearchTransactionsQuery, SearchTransactionsQueryVariables>;
export function useSearchTransactionsSuspenseQuery(baseOptions?: Apollo.SkipToken | Apollo.SuspenseQueryHookOptions<SearchTransactionsQuery, SearchTransactionsQueryVariables>): Apollo.UseSuspenseQueryResult<SearchTransactionsQuery | undefined, SearchTransactionsQueryVariables>;
export function useSearchTransactionsSuspenseQuery(baseOptions?: Apollo.SkipToken | Apollo.SuspenseQueryHookOptions<SearchTransactionsQuery, SearchTransactionsQueryVariables>) {
          const options = baseOptions === Apollo.skipToken ? baseOptions : {...defaultOptions, ...baseOptions}
          return Apollo.useSuspenseQuery<SearchTransactionsQuery, SearchTransactionsQueryVariables>(SearchTransactionsDocument, options);
        }
export type SearchTransactionsQueryHookResult = ReturnType<typeof useSearchTransactionsQuery>;
export type SearchTransactionsLazyQueryHookResult = ReturnType<typeof useSearchTransactionsLazyQuery>;
export type SearchTransactionsSuspenseQueryHookResult = ReturnType<typeof useSearchTransactionsSuspenseQuery>;
export type SearchTransactionsQueryResult = Apollo.QueryResult<SearchTransactionsQuery, SearchTransactionsQueryVariables>;