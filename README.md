<p align="center">
  <a href="https://kwatch.dev">
    <img src="./assets/logo.png" width="30%"/>
  </a>
  <br />
  <a href="https://kwatch.dev">
    <img src="https://img.shields.io/badge/%F0%9F%92%A1%20kwatch-website-00ACD7.svg" />
  </a>
  <a href="https://godoc.org/github.com/abahmed/kwatch">
    <img src="https://godoc.org/github.com/abahmed/kwatch?status.png" />
  </a>
  <a href="https://github.com/abahmed/kwatch/actions/workflows/check.yaml">
    <img src="https://github.com/abahmed/kwatch/workflows/Check/badge.svg?branch=main" />
  </a>
  <a href="https://goreportcard.com/report/github.com/abahmed/kwatch">
    <img src="https://goreportcard.com/badge/github.com/abahmed/kwatch" />
  </a>
  <a href="https://codecov.io/gh/abahmed/kwatch">
    <img src="https://codecov.io/gh/abahmed/kwatch/branch/main/graph/badge.svg?token=ZMCU75JJO7"/>
  </a>
  <a href="https://github.com/abahmed/kwatch/releases/latest">
    <img src="https://img.shields.io/github/v/release/abahmed/kwatch?label=kwatch" />
  </a>
  <a href="https://discord.gg/kzJszdKmJ7">
    <img src="https://img.shields.io/discord/911647396918870036?label=Discord&logo=discord">
  </a>
</p>

**kwatch** helps you monitor all changes in your Kubernetes(K8s) cluster, detects crashes in your running apps in realtime, and publishes notifications to your channels (Slack, Discord, etc.) instantly

## ⚡️ Getting Started

### Install

#### Using Helm

```shell
helm repo add kwatch https://kwatch.dev/charts
helm install [RELEASE_NAME] kwatch/kwatch --namespace kwatch --create-namespace --version 0.10.3
```

To get more details, please check [chart's configuration](https://github.com/abahmed/kwatch/blob/main/deploy/chart/README.md)

#### Using kubectl

You need to get config template to add your configs

```shell
curl  -L https://raw.githubusercontent.com/abahmed/kwatch/v0.10.3/deploy/config.yaml -o config.yaml
```

Then edit `config.yaml` file and apply your configuration

```shell
kubectl apply -f config.yaml
```

To deploy **kwatch**, execute following command:

```shell
kubectl apply -f https://raw.githubusercontent.com/abahmed/kwatch/v0.10.3/deploy/deploy.yaml
```

## High Level Architecture

<p>
 <img src="./assets/highlevelarchitecture.png" width="70%"/>
</p>

| Point                            | URL                                                                               |
|:---------------------------------|:--------------------------------------------------------------------------------- |
| `4.1`                            | <https://github.com/abahmed/kwatch/blob/main/main.go#L18>                           |
| `5.1.`                           | <https://github.com/abahmed/kwatch/blob/main/main.go#L21> / 24                      |
| `6.1.`                           | <https://github.com/abahmed/kwatch/blob/main/main.go#L36>                           |
| `7.0.`                           | <https://github.com/abahmed/kwatch/blob/main/main.go#L40>                           |
| `7.1.`                           | <https://github.com/abahmed/kwatch/blob/main/upgrader/upgrader.go#L16>              |
| `8.1.&8.2`                       | <https://github.com/abahmed/kwatch/blob/main/main.go#L46> / 52                      |
| `8.3.`                           | <https://github.com/abahmed/kwatch/blob/main/main.go#L53>                           |
| `9.0.`                           | <https://github.com/abahmed/kwatch/blob/main/main.go#L58>                           |
| `9.1.`                           | <https://github.com/abahmed/kwatch/blob/main/controller/start.go#L20>               |
| `9.2.`                           | <https://github.com/abahmed/kwatch/blob/main/controller/controller.go#L37>          |
| `9.3.`                           | <https://github.com/abahmed/kwatch/blob/main/controller/controller.go>              |
| `9.4.`                           | <https://github.com/abahmed/kwatch/tree/main/provider>                              |

## Configuration

### General

| Parameter                      | Description   |
|:-------------------------------|:-----------------------|
| `maxRecentLogLines`            | Optional Max tail log lines in messages, if it's not provided it will get all log lines |
| `namespaces`                   | Optional list of namespaces that you want to watch or forbid, if it's not provided it will watch all namespaces. If you want to forbid a namespace, configure it with `!<namespace name>`. You can either set forbidden namespaces or allowed, not both. |
| `reasons`                      | Optional list of reasons that you want to watch or forbid, if it's not provided it will watch all reasons. If you want to forbid a reason, configure it with `!<reason>`. You can either set forbidden reasons or allowed, not both.                     |
| `ignoreFailedGracefulShutdown` | If set to true, containers which are forcefully killed during shutdown (as their graceful shutdown failed) are not reported as error     |
| `ignoreContainerNames`         | Optional list of container names to ignore    |
| `ignorePodNames`               | Optional list of pod name regexp patterns to ignore    |
| `IgnoreLogPatterns`            | Optional list of regexp patterns of logs to ignore     |


### App

| Parameter                     | Description                                 |
|:------------------------------|:------------------------------------------- |
| `app.proxyURL` | used in outgoing http(s) requests except Kubernetes requests to cluster optionally |
| `app.clusterName` | used in notifications to indicate which cluster has issue |
| `app.disableStartupMessage` | If set to true, welcome message will not be sent to notification channels |
| `app.logFormatter` | used for setting custom formatter when app prints logs: text, json (default: text) |


### Upgrader

| Parameter                     | Description                                 |
|:------------------------------|:------------------------------------------- |
| `upgrader.disableUpdateCheck` | If set to true, does not check for and notify about kwatch updates |

### PVC Monitor

| Parameter                    | Description                                 |
|:-----------------------------|:------------------------------------------- |
| `pvcMonitor.enabled`         | to enable or disable this module (default: true) |
| `pvcMonitor.interval`        | the frequency (in minutes) to check pvc usage in the cluster  (default: 15) |
| `pvcMonitor.threshold`       | the percentage of accepted pvc usage. if current usage exceeds this value, it will send a notification (default: 80) |


### Node Monitor

| Parameter                    | Description                                 |
|:-----------------------------|:------------------------------------------- |
| `nodeMonitor.enabled`        | to enable or disable node monitoring (default: true) |


### Argo CD

When enabled, Slack and Microsoft Teams alerts link to the Argo CD application
that manages the crashed workload. kwatch reads the
`argocd.argoproj.io/tracking-id` annotation of the pod's Deployment,
StatefulSet, DaemonSet, ReplicaSet, Job or CronJob. This annotation is there
when Argo CD uses annotation tracking, which is the default since Argo CD 3.0.
Alerts for other workloads are not changed.

| Parameter          | Description                                 |
|:-------------------|:------------------------------------------- |
| `argocd.enabled`   | to enable or disable Argo CD links (default: false) |
| `argocd.url`       | address of the Argo CD UI, e.g. `https://argocd.example.com`. If it's not set, kwatch reads the `url` key of the `argocd-cm` ConfigMap |
| `argocd.namespace` | namespace of Argo CD, which holds `argocd-cm` and the Applications (default: argocd) |

kwatch needs `get` on `jobs` and `cronjobs`, and on the `argocd-cm` ConfigMap
when `argocd.url` is not set. The manifests in `deploy/` include these rules.



### Alerts

#### Slack

<p>
  <img src="./assets/slack.png" width="30%"/>
</p>

If you want to enable Slack, provide either a webhook URL or a bot token with channel.

| Parameter                        | Description                                 |
|:---------------------------------|:------------------------------------------- |
| `alert.slack.webhook`            | Slack webhook URL                           |
| `alert.slack.token`              | Slack Bot token (xoxb-...). If provided, takes precedence over webhook |
| `alert.slack.channel`            | Required when using token. For webhooks, used by legacy webhooks to send messages to specific channel instead of default one |
| `alert.slack.title`              | Customized title in slack message           |
| `alert.slack.text`               | Customized text in slack message            |
| `alert.slack.routes`             | Rules to route alerts to extra channels based on pod labels (token mode only) |

With a bot token you can route alerts to different channels based on pod labels.
Each route lists label regexes (all must match; unanchored, use `^...$` to match
the full value) and the channels to notify. All matching routes apply. Set
`includeDefault: true` on a route to also send matching events to the default
`channel`. Events matching no route, and messages without labels (e.g. PVC
alerts), go to the default `channel`.

```yaml
alert:
  slack:
    token: xoxb-...
    channel: "#alerts-default"
    routes:
      - labels:
          app: "^payments-.*"
          tier: "backend"
        channels:
          - "#payments-alerts"
          - "#backend-oncall"
        includeDefault: true  # also notify #alerts-default
      - labels:
          team: "platform"
        channels:
          - "#platform-alerts"
```

#### Discord

<p>
  <img src="./assets/discord.png" width="30%"/>
</p>

If you want to enable Discord, provide the webhook with optional text and title

| Parameter                        | Description                                 |
|:---------------------------------|:------------------------------------------- |
| `alert.discord.webhook`          | Discord webhook URL                         |
| `alert.discord.title`            | Customized title in discord message         |
| `alert.discord.text`             | Customized text in discord message          |

#### Email

<p>
  <img src="./assets/email.png" width="50%"/>
</p>

If you want to enable Email, provide the from and to emails with host and the port

| Parameter                        | Description                                 |
|:---------------------------------|:------------------------------------------- |
| `alert.email.from`               | From email                                  |
| `alert.email.password`           | From email Password                         |
| `alert.email.host`               | provide the host                            |
| `alert.email.port`               | provide the port                            |
| `alert.email.to`                 | the receiver email                          |

#### PagerDuty

<p>
  <img src="./assets/pagerduty.png" width="50%"/>
</p>

If you want to enable PagerDuty, provide the integration key

| Parameter                        | Description                                 |
|:---------------------------------|:------------------------------------------- |
| `alert.pagerduty.integrationKey` | PagerDuty integration key [more info](https://support.pagerduty.com/docs/services-and-integrations) |

#### Telegram

<p>
  <img src="./assets/telegram.png" width="50%"/>
</p>

If you want to enable Telegram, provide a valid token and the chat Id.

| Parameter                        | Description                                     |
|:---------------------------------|:------------------------------------------------|
| `alert.telegram.token`           | Telegram token                                  |
| `alert.telegram.chatId`          | Telegram chat id                                |

#### Microsoft Teams

<p>
  <img src="./assets/teams.png" width="50%"/>
</p>

kwatch posts to a Teams channel through a Teams Workflows webhook. Office 365
connector webhooks (`*.webhook.office.com`) were retired by Microsoft in May
2026 and are not supported.

1. In Teams, open **Workflows**, choose the template **Send webhook alerts to
   a channel**, pick the team and channel, and save.
2. Copy the webhook URL the workflow shows. Leave **Who can trigger** set to
   **Anyone**: kwatch sends no token.
3. Add a co-owner to the workflow, so it keeps an owner if its creator leaves.
4. Set the URL as `alert.teams.webhook`, or in the `TEAMS_WEBHOOK` environment
   variable. The URL works like a password: anyone who has it can post to the
   channel. Prefer the environment variable, filled from a Kubernetes secret.

| Parameter                   | Description                                                                 |
|:----------------------------|:----------------------------------------------------------------------------|
| `alert.teams.webhook`       | Teams Workflows webhook URL; falls back to the `TEAMS_WEBHOOK` environment variable |
| `alert.teams.title`         | Card title (default: `⛑ kwatch detected a crash in pod`)                    |
| `alert.teams.text`          | Optional text shown under the title                                         |
| `alert.teams.includeLogs`   | Show container logs in the card (default: `true`)                           |
| `alert.teams.includeEvents` | Show pod events in the card (default: `true`)                               |
| `alert.teams.maxRetries`    | Attempts per message on throttling, server and network errors (default: `3`) |
| `alert.teams.retryDelay`    | Seconds before the first retry; doubles after each one (default: `5`)       |
| `alert.teams.timeout`       | Seconds to wait for each request (default: `10`)                            |
| `alert.teams.rateLimit`     | Messages allowed per `ratePeriod`; more are skipped and counted (default: `20`) |
| `alert.teams.ratePeriod`    | Rate limit window in seconds (default: `300`)                               |

Teams answers `202 Accepted` as soon as the workflow has the message. If
posting it fails after that, for example because the bot can't post to the
channel, only the workflow's run history shows the failure. The template posts
as the Flow bot, which Microsoft limits to 25 posts per 5 minutes per
connection; the default rate limit stays below that, and the next card says how
many alerts were skipped. Cards are trimmed to fit the Teams message size limit
of about 28 KB, dropping the oldest log lines first.

#### Rocket Chat

<p>
  <img src="./assets/rocketchat.png" width="50%"/>
</p>

If you want to enable Rocket Chat, provide the webhook with optional text

| Parameter                  | Description                            |
|:---------------------------|:---------------------------------------|
| `alert.rocketchat.webhook` | Rocket Chat webhook URL                |
| `alert.rocketchat.text`    | Customized text in rocket chat message |

#### Mattermost

<p>
  <img src="./assets/mattermost.png" width="45%"/>
</p>

If you want to enable Mattermost, provide the webhook with optional text and title

| Parameter                             | Description                               |
|:--------------------------------------|:----------------------------------------- |
| `alert.mattermost.webhook`            | Mattermost webhook URL                    |
| `alert.mattermost.title`              | Customized title in Mattermost message    |
| `alert.mattermost.text`               | Customized text in Mattermost message     |

#### Opsgenie

<p>
  <img src="./assets/opsgenie.png" width="45%"/>
</p>

If you want to enable Opsgenie, provide the API key with optional text and title

| Parameter                             | Description                             |
|:--------------------------------------|:--------------------------------------- |
| `alert.opsgenie.apiKey`               | Opsgenie API Key                        |
| `alert.opsgenie.title`                | Customized title in Opsgenie message    |
| `alert.opsgenie.text`                 | Customized text in Opsgenie message     |

#### Matrix

<p>
  <img src="./assets/matrix.png" width="45%"/>
</p>

If you want to enable Matrix, provide homeServer, accessToken and internalRoomID
with optional text and title

| Parameter                           | Description                            |
|:------------------------------------|:-------------------------------------- |
| `alert.matrix.homeServer`           | HomeServer URL                         |
| `alert.matrix.accessToken`          | Account access token                   |
| `alert.matrix.internalRoomID`       | Internal room ID                       |
| `alert.matrix.title`                | Customized title in message            |
| `alert.matrix.text`                 | Customized text in message             |

#### DingTalk

If you want to enable DingTalk, provide accessToken with optional secret and
title

| Parameter                           | Description                            |
|:------------------------------------|:-------------------------------------- |
| `alert.dingtalk.accessToken`        | Chat access token                      |
| `alert.dingtalk.secret`             | Optional secret used to sign requests  |
| `alert.dingtalk.title`              | Customized title in message            |

#### FeiShu

<p>
  <img src="./assets/feishu.png" width="45%"/>
</p>
If you want to enable FeiShu, provide accessToken with optional secret and
title

| Parameter                | Description                 |
|:-------------------------|:----------------------------|
| `alert.feishu.webhook`   | FeiShu bot webhook URL      |
| `alert.feishu.title`     | Customized title in message |

#### Zenduty

<p>
  <img src="./assets/zenduty.png" width="45%"/>
</p>
If you want to enable Zenduty, provide IntegrationKey with optional alert type

| Parameter                      | Description                 |
|:-------------------------------|:----------------------------|
| `alert.zenduty.integrationKey` | Zenduty integration Key     |
| `alert.zenduty.alertType`      | Optional alert type of incident: critical, acknowledged, resolved, error, warning, info (default: critical) |

#### Google Chat

<p>
  <img src="./assets/googlechat.png" width="50%"/>
</p>

If you want to enable Rocket Chat, provide the webhook with optional text

| Parameter                  | Description                            |
|:---------------------------|:---------------------------------------|
| `alert.googlechat.webhook` | Google Chat webhook URL                |
| `alert.rocketchat.text`    | Customized text in Google Chat message |

#### Custom webhook

If you want to enable custom webhook, provide url with optional headers and
basic auth

| Parameter                 | Description                     |
|:--------------------------|:--------------------------------|
| `alert.webhook.url`       | Webhook URL                     |
| `alert.webhook.headers`   | optional list of name and value |
| `alert.webhook.basicAuth` | optional username and password  |

### Cleanup

```shell
kubectl delete -f https://raw.githubusercontent.com/abahmed/kwatch/v0.10.3/deploy/config.yaml
kubectl delete -f https://raw.githubusercontent.com/abahmed/kwatch/v0.10.3/deploy/deploy.yaml
```

## 👍 Contribute & Support

+ Add a [GitHub Star](https://github.com/abahmed/kwatch/stargazers)
+ [Suggest new features, ideas and optimizations](https://github.com/abahmed/kwatch/issues)
+ [Report issues](https://github.com/abahmed/kwatch/issues)

## 🚀 Who uses kwatch?

**kwatch** is being used by multiple entities including, but not limited to

[<img src="./assets/users/trella.png"/>](https://www.trella.app)
[<img src="./assets/users/ibec-systems.svg" width="50%"/>](https://ibecsystems.com/en#/)
[<img src="./assets/users/justwatch.png" width="50%"/>](https://www.justwatch.com/us/talent)

If you want to add your entity, [open issue](https://github.com/abahmed/kwatch/issues) to add it

## 💻 Contributors

<a href="https://github.com/abahmed/kwatch/graphs/contributors">
  <img src="https://contributors-img.firebaseapp.com/image?repo=abahmed/kwatch" />
</a>

## ⭐️ Stargazers

<img src="https://api.star-history.com/svg?repos=abahmed/kwatch&type=Date" alt="Stargazers over time" style="max-width: 100%">

## 👋 Get in touch

Feel free to chat with us on [Discord](https://discord.gg/kzJszdKmJ7) if you have questions, or suggestions

## ⚠️ License

kwatch is licensed under [MIT License](LICENSE)
