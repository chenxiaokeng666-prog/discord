flake:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.services.scoifa-bot;
in
{
  options.services.scoifa-bot = {
    enable = lib.mkEnableOption "the SCOIFA community Discord bot";
    package =
      lib.mkPackageOption flake.packages.${pkgs.stdenv.hostPlatform.system} "SCOIFA Discord bot"
        {
          default = [ "default" ];
        };
    guild = lib.mkOption {
      type = lib.types.strMatching "[1-9][0-9]{0,19}";
      description = "Discord guild ID for this bot instance.";
    };
    timezone = lib.mkOption {
      type = lib.types.str;
      default = "Asia/Kolkata";
      description = "IANA timezone for entering event start times.";
    };
    githubOrg = lib.mkOption {
      type = lib.types.nullOr (lib.types.strMatching "[A-Za-z0-9][A-Za-z0-9-]{0,38}");
      default = null;
      description = "Public GitHub organization for contribution discovery.";
    };
    communityFile = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      description = "Absolute path to the optional community directory YAML.";
    };
    tokenFile = lib.mkOption {
      type = lib.types.str;
      description = "Absolute path to a runtime bot token outside the Nix store.";
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [
      {
        assertion = lib.hasPrefix "/" cfg.tokenFile && !lib.hasPrefix "/nix/store/" cfg.tokenFile;
        message = "services.scoifa-bot.tokenFile must be an absolute path outside the Nix store.";
      }
      {
        assertion = cfg.communityFile == null || lib.hasPrefix "/" cfg.communityFile;
        message = "services.scoifa-bot.communityFile must be an absolute path.";
      }
    ];

    systemd.services.scoifa-bot = {
      description = "SCOIFA community Discord bot";
      wantedBy = [ "multi-user.target" ];
      wants = [ "network-online.target" ];
      after = [ "network-online.target" ];
      serviceConfig = {
        ExecStart =
          "${cfg.package}/bin/scoifa-bot --guild ${cfg.guild} --timezone ${lib.escapeShellArg cfg.timezone} --database /var/lib/scoifa-bot/community.db"
          + lib.optionalString (cfg.githubOrg != null) " --github-org ${cfg.githubOrg}"
          + lib.optionalString (cfg.communityFile != null) " --community %d/community.yaml";
        DynamicUser = true;
        StateDirectory = "scoifa-bot";
        StateDirectoryMode = "0700";
        LoadCredential = [
          "discord-token:${cfg.tokenFile}"
        ]
        ++ lib.optional (cfg.communityFile != null) "community.yaml:${cfg.communityFile}";
        Environment = "SCOIFA_BOT_TOKEN_FILE=%d/discord-token";
        Restart = "on-failure";
        RestartSec = "15s";
        NoNewPrivileges = true;
        PrivateTmp = true;
        ProtectSystem = "strict";
        ProtectHome = true;
      };
    };
  };
}
