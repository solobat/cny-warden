const path = require("node:path");

const serverDir = __dirname;

module.exports = {
  apps: [
    {
      name: "cny-warden-api",
      cwd: serverDir,
      script: path.join(serverDir, "scripts", "run-binary.sh"),
      interpreter: "none",
      exec_mode: "fork",
      instances: 1,
      autorestart: true,
      watch: false,
      min_uptime: "5s",
      max_restarts: 10,
      restart_delay: 1000,
      exp_backoff_restart_delay: 100,
      max_memory_restart: "256M",
      kill_timeout: 10000,
      listen_timeout: 10000,
      time: true,
      merge_logs: true,
      out_file: path.join(serverDir, "logs", "api.log"),
      error_file: path.join(serverDir, "logs", "api-error.log"),
      env: {
        CNY_WARDEN_ADDR: "127.0.0.1:17830",
        CNY_WARDEN_DATA_DIR: "data",
      },
    },
  ],
};
