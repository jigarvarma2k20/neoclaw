# NeoClaw

NeoClaw is an agentic core protocol written in Go. It handles memory persistence using SQLite, integrates with multiple LLM providers (OpenAI, Anthropic, Gemini, Z.AI), and operates across CLI and Telegram platforms. The agent also natively supports sending emails via SMTP.

## Prerequisites

- [Go](https://go.dev/dl/) 1.22 or higher installed on your system.
- An API key from one of the supported LLM providers.

## Setup Instructions

1. **Clone the repository** (if you haven't already) and navigate into the project directory:
   ```bash
   cd neoclaw
   ```

2. **Install Dependencies**:
   This project uses Go modules. Download the required dependencies by running:
   ```bash
   go mod download
   ```

3. **Environment Setup**:
   NeoClaw relies on environment variables for configuration. We use `godotenv` to load these values automatically from a `.env` file.

   Copy the sample environment file to create your own configuration:
   ```bash
   cp .env.sample .env
   ```

## Configuration

Open the `.env` file and configure the sub-systems you need based on the sections below.

### 🧠 LLM Providers
You must provide exactly **one** primary LLM provider API key for the brain of the agent:
- `OPENAI_API_KEY` (Defaults to gpt-4o)
- `ANTHROPIC_API_KEY` (Defaults to claude-3-5-sonnet)
- `GEMINI_API_KEY` (Defaults to gemini-2.5-flash)
- `ZAI_API_KEY` (Defaults to GLM-4.7-Flash)

*(Optional)* Override the default model selection using the `NEOCLAW_MODEL` variable.

### 📱 Platforms

#### CLI (Built-in)
The CLI platform requires no additional configuration. It runs natively in your terminal. 

#### Telegram Adapter
To interact with NeoClaw over Telegram, configure the following:
- `TELEGRAM_BOT_TOKEN`: The token provided by BotFather.
- `TELEGRAM_AUTHORIZED_USERS`: A comma-separated list of Telegram User IDs allowed to interact with the bot.

> **Note**: For security, the Telegram bot only responds to Direct Messages or when explicitly replied to in a group setting by authorized users.

### 🛠 Tools

#### Email Delivery (SMTP)
To enable the agent to send actual emails (including rich HTML templates), configure your SMTP details:
- `SMTP_HOST`: e.g., smtp.gmail.com
- `SMTP_PORT`: e.g., 587
- `SMTP_USERNAME`: Your login email
- `SMTP_PASSWORD`: Your password (for Gmail, this MUST be an App Password)
- `SMTP_FROM`: The address mask to send emails From

## Running the Application

To start the agent, ensure your `.env` file is configured correctly and run:
```bash
go run .
```

The system will:
1. Initialize the SQLite databank (`neoclaw.db`) for memory persistence.
2. Auto-register internal tools.
3. Connect to the specified LLM.
4. Hook the Telegram adapter (if a token is provided).
5. Start the heartbeat subsystem and present you with a CLI prompt `[~]>`.

From the CLI prompt, you can type queries directly to the agent. Type `exit` or `quit` to gracefully shut down the application. Type `reset` or `clear` to flush the active CLI session memory.

## Platforms

- **CLI**: Runs interactively as soon as you execute the binary.
- **Telegram**: If configured, the bot will poll Telegram for messages in the background. It employs an authorization layer, so only Telegram User IDs specified in the `TELEGRAM_AUTHORIZED_USERS` environment variable will receive responses. It also only responds in direct messages or when explicitly replied to in a group setting.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
