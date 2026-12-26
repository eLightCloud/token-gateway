import type { TFunction } from 'i18next'

export function privacyPolicyText(t: TFunction): string {
  return [
    t(
      '**Account and usage data.** We use account details, organization membership, IP addresses, request IDs, model names, usage and billing records to provide access, calculate charges, resolve issues and prevent misuse.'
    ),
    t(
      '**Model requests.** Your inputs and attachments are sent to the model provider handling your request. Providers may process data in other regions under their own policies. Check your authorization before submitting sensitive information.'
    ),
    t(
      '**Access and retention.** Authorized administrators can view usage and cost records within their scope. Retention depends on the record type, service needs, contractual terms and applicable law.'
    ),
    t(
      '**Your rights.** To access, correct or delete personal information, or to withdraw consent, contact your organization’s administrator or the service contact in your agreement. We may need to verify your identity.'
    ),
  ].join('\n\n')
}

export function userAgreementText(t: TFunction): string {
  return [
    t(
      '**Account and keys.** Use your account and API keys only within your authorization. Keep them private. If a key is exposed, disable it promptly and contact your administrator.'
    ),
    t(
      '**Acceptable use.** Only submit content you are authorized to use. Follow applicable laws and the rules of your organization and model provider. Do not infringe the rights of others, bypass access limits or disrupt the service.'
    ),
    t(
      '**Usage and charges.** Model calls may incur charges. Check the applicable rates and account terms before use. For billing questions, provide the request ID and time to your administrator or service contact.'
    ),
    t(
      '**Results and availability.** AI outputs may contain errors. Review them before use. Provider updates, maintenance or access restrictions may affect model availability.'
    ),
    t(
      '**Service terms.** If your organization has a separate service agreement, its terms govern the matters it covers, subject to applicable law.'
    ),
  ].join('\n\n')
}
