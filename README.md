# Trello-lite Distributed Microservices Web Application

Trello-lite is a distributed Kanban task and project management system structured as a set of five Go microservices and a dynamic HTML5/CSS/HTMX frontend.

## Architecture Diagram

```mermaid
graph TD
    Client[Browser / HTMX] -->|HTTP / Cookies / Port 8080| Gateway[API Gateway]
    
    Gateway -->|JWT Validation / Auth Proxy with X-User-ID| WebService[Web Frontend Service :8083]
    Gateway -->|No Auth / Router Proxy| UserService[User Service :8081]
    Gateway -->|JWT Validation / Auth Proxy with X-User-ID| BoardService[Board & Card Service :8082]
    
    WebService -->|Direct/Internal Call with X-User-ID| BoardService
    
    UserService -->|SQLite| UserDB[(SQLite: user.db)]
    BoardService -->|SQLite| BoardDB[(SQLite: board.db)]
    BoardService -->|Publish Events| RedisStream[Redis Stream: due-date-events]
    
    RedisStream -->|Subscribe & Log Reminders| NotificationService[Notification Service]
```

## Security & Session Implementation

1. **Centralized JWT Validation**: The **API Gateway** is the only service that validates JWT tokens. It extracts the JWT from either the `Authorization` header or a secure cookie (`trello_session`) and passes `X-User-ID` downstream.
2. **Double Submit CSRF Protection**: The `web-service` sets a secure `trello_csrf` cookie and embeds the token in a meta tag. HTMX sends it back as the `X-CSRF-Token` header. The Gateway validates that they match on all mutating requests.
3. **Session Expiry**: Sessions expire after 24 hours. When they expire, the Gateway issues a `401 Unauthorized` response with an `HX-Redirect: /login` header, prompting HTMX to reload the browser to the login page.

---

## Directory Structure

```text
trello-lite/
├── docker-compose.yml              # Container orchestration
├── README.md                       # Documentation
├── api-gateway/                    # Routing, Centralized JWT Auth, CSRF check, Rate limiter
├── user-service/                   # User Registration & Authentication (SQLite)
├── board-service/                  # Board, List, and Card CRUD (SQLite, Redis Publisher)
├── notification-service/           # Redis Streams Consumer (Reminder logging)
└── web-service/                    # Go HTML Templates & HTMX Handlers
    ├── templates/                  # Go templates (layout, login, dashboard, board)
    └── static/                     # CSS styling (index.css)
```

---

## Running the Application

To build and start all containers, make sure Docker Desktop is open and run this command in the root folder:

```bash
docker-compose up --build
```

Access the web interface at:
**`http://localhost:8080`**

---

## End-to-End Verification Walkthrough

1. **Register**: Access `http://localhost:8080/register` (or click "Register" on the login page) and create an account.
2. **Log In**: Log in using your email and password. A secure cookie (`trello_session`) is set.
3. **Create a Board**: On the dashboard, click **"Create New Board"**, fill in the title (e.g. "Sprint Planner"), and save.
4. **Create a List**: Open the board and click **"+ Add Another List"**. Enter titles like "To Do" or "Done".
5. **Create a Card**: Click the **"+"** button on any list. In the modal, fill out the Title, Description, and select a **Due Date**.
6. **Verify Notifications**:
   Open a separate shell and check the docker container logs for the notification service:
   ```bash
   docker logs notification-service
   ```
   You will see the consumer print the card due-date details:
   ```text
   --------------------------------------------------------------------------------
   ⏰ [NOTIFICATION SERVICE REMINDER] ⏰
   👉 Event:    created
   👉 Card ID:  1
   👉 Title:    "Configure Docker Compose"
   👉 Due Date: 2026-07-10T12:00:00Z
   --------------------------------------------------------------------------------
   ```
