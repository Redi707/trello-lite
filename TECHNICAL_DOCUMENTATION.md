# Trello-lite - Technical Documentation

## 1. Overview
Trello-lite is a distributed Kanban task and project management system structured as a set of five Go microservices and a dynamic HTML5/CSS/HTMX frontend. The system leverages independent services for routing, user accounts, boards/cards operations, and message consuming, ensuring high availability, data isolation, and efficient real-time interface rendering.

## 2. System Components
*   **API Gateway (Go)**: Handles centralized request routing, rate limiting, and double-submit CSRF token validation.
*   **User Service (Go)**: Manages user registration, login operations, password hashing (bcrypt), and stores user profiles in a dedicated SQLite database (`user.db`).
*   **Board & Card Service (Go)**: Handles core board layouts, list columns, cards, card commenting, and board members. Persists details in `board.db` and publishes modification events to Redis.
*   **Notification Service (Go)**: Processes background notifications by consuming events from Redis Streams and logs alerts to `notification.db`.
*   **Web Frontend Service (Go)**: Renders HTML templates dynamically via Go's `html/template` engine, integrates HTMX for lightweight client-side swapping, and broadcasts Server-Sent Events (SSE) for live updates.
*   **Redis**: Acts as the message broker for internal asynchronous communication using Redis Streams, and manages pub/sub topics for user updates.
*   **SQLite**: Embedded relational database engines used in `user-service`, `board-service`, and `notification-service`, ensuring complete database and service isolation.

## 3. Architecture Description
The system follows a microservices-based model with an API Gateway acting as a single entrypoint. Downstream communication between services occurs via structured internal HTTP APIs or asynchronously using Redis Streams.

### Architecture Flow Diagram
```text
  [Browser / HTMX Client]
            |
     (Port 8080 HTTP)
            v
     [ API Gateway ] -------- (JWT & CSRF Verification)
            |
      +-----+-----------------------+---------------------+
      | (:8083)                     | (:8081)             | (:8082)
      v                             v                     v
 [Web Service]                 [User Service]      [Board Service]
      |                             |                     |
 (Render HTML / SSE)           [sqlite: user.db]   [sqlite: board.db]
      |                                                   |
      +-- (Direct Fetch calls) -------------------------->| (Publish events)
                                                          v
                                                   [Redis Stream]
                                                          |
                                                    (Asynchronous)
                                                          v
                                               [Notification Service]
                                                          |
                                              [sqlite: notification.db]
```

## 4. API Overview
The API is versioned (`/api/v1`) and serves distinct functional areas:
*   **Authentication**: Registration (`/api/v1/users/register`), Login (`/api/v1/users/login`), and token revocation.
*   **Boards**: Creation, detail retrieval, archiving, and member roles.
*   **Lists**: Column column CRUD and vertical card reordering.
*   **Cards**: Details, descriptions, assignee user, due date updates, and comments.
*   **Notifications**: Read status checks, clearing feeds, and event-based history.

## 5. Messaging and Processing
State-mutating events (card creation, comments, assignments) are processed asynchronously to maintain high responsiveness. When a change happens, the Board Service publishes a JSON-serialized event to the Redis Stream `due-date-events`. The Notification Service runs a background loop using Redis Consumer Groups (`notification-group`) to process events reliably. The service acknowledges processed streams using `XACK`, preventing duplicate message processing.

## 6. Security & Session Implementation
*   **Centralized JWT Validation**: The API Gateway intercepts incoming requests. If a valid JWT cookie (`trello_session`) or header is present, the gateway extracts the user information and injects an `X-User-ID` header downstream.
*   **Double Submit CSRF**: The Web Service sets a `trello_csrf` cookie and embeds the token in templates. HTMX passes this token in the `X-CSRF-Token` header. The Gateway validates that they match on all mutating requests.
*   **Session Expiry**: Sessions are configured to expire after 24 hours. When a session expires, the Gateway issues a 401 Unauthorized redirect header (`HX-Redirect: /login`) to refresh the browser's view.

## 7. Concurrency and Reliability
*   **Go Goroutines**: The backends utilize Go's lightweight thread scheduler for concurrent handling of database and network requests.
*   **Redis Streams**: Trello-lite uses Redis Streams for reliable, multi-consumer group queueing.
*   **Service Statelessness**: All microservice instances run statelessly, facilitating fast replication and deployment behind load balancers.

## 8. Real-time Capabilities
Instead of polling, the frontend uses Server-Sent Events (SSE) to update the Kanban board in real time. The Web Service exposes an SSE endpoint (`/boards/{id}/live`) that subscribes to a Redis pub/sub channel. Whenever a card or board is updated, an event is published and broadcasted directly to all active browser clients, which update the UI automatically using HTMX.

## 9. Known Limitations
*   **SQLite Locking**: Because SQLite uses file-level locking for writes, concurrent heavy write requests can occasionally lead to database locks.
*   **Console Notification Logs**: While the Notification Service persists messages to sqlite (`notification.db`), actual user delivery is simulated via console logging rather than sending real emails.
