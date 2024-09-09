# Make pRPC Queries

`usePrpcServiceClient` from `@/common/hooks/prpc_query` provides an integration
solution for making pRPC queries. It
* is designed to work with code-generated pRPC client and react-query, and
* takes care of user session management, auth token injection, cache key generation, and
* provides support for automatic request batching.

## Prerequisite: generate proto bindings
If you want to send pRPC queries to a new service, follow
[this instruction](./add_new_prpc_service.md) to set up a new service.

## Code examples
### Declare a client.
```typescript
// Add a hook to construct the client.
// This is typically placed in a `@/<business-domain>/hooks/prpc_clients.ts`
// package. Constructing the client in a single place makes it less likely to
// provide a wrong host to the client implementation. The exact placement of
// the client construction hook does not matter a lot. It only affects code-
// splitting.
function useBuildsClient() {
  return usePrpcServiceClient({
    host: SETTINGS.buildbucket.host,
    ClientImpl: BuildsClientImpl,
  });
}
```

### Make a pRPC request with react-query.
```typescript
function MyComponent() {
  // Constructs a client decorated with methods that helps with react-query
  // integration. Note that the client can also be used as a regular client.
  // e.g. `client.SearchBuilds(...)` will work as expected.
  const client = useBuildsClient();

  const regularQuery = useQuery(
    // `.query` is a helper method that takes the same parameter as the RPC
    // method it attaches to, and returns a ReactQuery option with `queryKey`
    // and `queryFn` populated. The `queryKey` includes
    //  * the user's identity, and
    //  * the host of the service, and
    //  * the name of the service, and
    //  * additional headers being passed to the service, and
    //  * the name of the RPC method, and
    //  * the serialized request object.
    client.SearchBuilds.query(
      // `.fromPartial` makes all fields on the request message optional.
      // It's recommended to use this. Without it, your code may run into type
      // issue when a new proto field is added to the request message. However,
      // using it means you are slightly more likely to miss required fields.
      SearchBuildsRequest.fromPartial({
        // Specify query parameters here.
        /* ... */
      }),
    ),
  );

  /* ... */
}
```

### Customize the pRPC react-query.
```typescript
function MyComponent() {
  const client = useBuildsClient();

  const customizedQuery = useQuery({
    // Because `.query` simply returns a ReactQuery option, you can easily add
    // more options or override options using the object spread syntax
    // (`{...defaultValues, props: 'customized-value'}`).
    ...client.SearchBuilds.query(
      SearchBuildsRequest.fromPartial({
        /* ... */
      }),
    ),
    // It's usually a good idea to cast the return type here so
    // 1. you don't need to cast it elsewhere, and
    // 2. the type casting is located close to where the data is sourced.
    select: (data) => data as OutputSearchBuildsResponse,
  });

  /* ... */
}
```

### Make a paginated pRPC request with react-query.
```typescript
function MyComponent() {
  const client = useBuildsClient();

  const paginatedQuery = useInfiniteQuery(
    // In addition to `queryKey` and `queryFn`, `.queryPaged` also populates the
    // `getNextPageParam`. It assumes the RPC uses the AIP-158 pagination. i.e.
    // The request message must take a `pageToken` field while the response
    // message must have a `nextPageToken` field.
    client.SearchBuilds.queryPaged(
      SearchBuildsRequest.fromPartial({
        /* ... */
      }),
    ),
  );

  /* ... */
}
```

### Automatically batch pRPC queries.
```typescript
function useBatchedBuildsClient(maxBatchSize = 200) {
  return usePrpcServiceClient(
    {
      host: SETTINGS.buildbucket.host,
      // You need to provide a `ClientImpl` that can batch requests together.
      // See `@/proto_utils/batched_clients/*` for a list of Batched enabled
      // client implementations.
      ClientImpl: BatchedBuildsClientImpl,
    },
    // Additional params to the `ClientImpl` constructor can be provided here.
    // Note that they must be serializable. The serialized params will be used
    // as a key to decide whether an existing client instance will be returned,
    // or a new instance needs to be created.
    //
    // Note that only requests made to the same client instance will be batched
    // together.
    { maxBatchSize },
  );
}

function MyComponent() {
  const client = useBatchedBuildsClient();

  const justLikeARegularQuery = useQuery(
    // Usually (depending on the implementation of the `ClientImpl`), the batch
    // client can just be used as a regular client, except that all the queries
    // sent in the same rendering cycle will be batched together, regardless
    // which component made the request.
    client.SearchBuilds.query(
      SearchBuildsRequest.fromPartial({
        /* ... */
      }),
    ),
  );

  const justLikeARegularQueryWithAdditionalLatency = useQuery(
    client.SearchBuilds.query(
      SearchBuildsRequest.fromPartial({
        /* ... */
      }),
      // Depending on the implementation of the `ClientImpl`, you might be able
      // to specify a `maxPendingMs`. The requests will wait up to
      // `maxPendingMs` before they are sent. This allows you to batch requests
      // across rendering cycles.
      { maxPendingMs: 100 },
    ),
  );

  /* ... */
}
```

### Make pRPC query with additional headers.
```typescript
function useBuildsClient(additionalHeaders: HeadersInit) {
  return usePrpcServiceClient({
    host: SETTINGS.buildbucket.host,
    ClientImpl: BuildsClientImpl,
    // This is useful for passing additional gRPC metadata through headers.
    additionalHeaders,
  });
}
```

### Make pRPC query using ID token instead of access token.
```typescript
import { useGetIdToken } from '@/common/components/auth_state_provider';

function useBuildsClient() {
  return usePrpcServiceClient({
    host: SETTINGS.buildbucket.host,
    ClientImpl: BuildsClientImpl,
    // Most LUCI services use access token to authenticate pRPC requests.
    // By default, `useGetAccessToken` is used. In case you need to call a
    // services that uses the ID token, you can override `initUseGetAuthToken`.
    initUseGetAuthToken: useGetIdToken,
  });
}
```
