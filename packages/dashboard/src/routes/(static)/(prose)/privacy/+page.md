<div class="prose">

# Privacy Policy

**Last Updated: December 27, 2026**

At PocketHost, we are committed to protecting your privacy and ensuring the security of your data. This Privacy Policy outlines how we collect, use, and safeguard your information when you use our services.

## 1. Introduction

PocketHost provides hosting services for PocketBase applications. PocketHost is run by **Allfree Group LLC**, doing business as PocketHost, 255 North Sierra, Reno, Nevada 89501, USA. By using our services, you agree to the collection and use of information in accordance with this policy.

This policy covers data about you as a PocketHost customer ("account data"), such as your email address, your login, the list of your instances, your plan and your support messages. PocketHost decides how account data is used and is responsible for it.

Data stored in your instances (your app's database, uploaded files, backups, logs, your instance settings and environment variables, and the requests to your app) is yours. PocketHost processes it only on your behalf. That data is covered by our [Data Processing Agreement](/dpa), and the companies that help us host it are listed on our [Sub-processors](/sub-processors) page.

## 2. Data Collection and Usage

### 2.1 Information We Collect

- **Personal Information**: We collect the personal information that you provide to us, such as your email address. This information is necessary for account creation, authentication, and communication purposes.

- **Account Records**: We keep records of your account: your login (a password hash, or a link to the account you sign in with), your instances (their names, regions and versions), your API tokens, your plan and subscription status, usage statistics, and the messages you send to support.

### 2.2 How We Use Your Information

- **Communication**: Your email address is used solely for transactional communications (like account confirmations, password resets, and service notifications) and for sending you updates about our services.

- **Why We May Use It**: We use account data to provide the service you signed up for: your account, your login, your instances, service emails and support. That is our contract with you, and we can't run your account without your email address. We use usage statistics, security records, support tools and updates about our services because we have a legitimate interest in running, securing and improving PocketHost. Analytics cookies are used only with your consent. We may also use account data where the law requires it.

- **No Third-Party Sales**: We do not sell or rent your personal information to any third parties.

- **Authorized Third Parties**: We may share your information with third-party service providers who are authorized to communicate on our behalf, solely for the purpose of providing our services to you.

### 2.3 Payments

- **Merchant of Record**: When you buy a plan, you pay on a checkout page run by **Link** (a Stripe company) or **Lemon Squeezy**, which sell to you as the merchant of record. They collect your payment details, billing address and email to process the payment, calculate tax and prevent fraud. They handle that information under their own privacy policies: [Link](https://link.com/privacy), [Stripe](https://stripe.com/privacy) and [Lemon Squeezy](https://www.lemonsqueezy.com/privacy).

- **What We Receive**: PocketHost never sees or stores your full card number. We receive your email address, what you bought, and the status of your subscription, so we can give your account its instances.

### 2.4 Aggregate Data

- **Public Statistics**: We may publish aggregate data such as user counts, instance counts, and other platform statistics. This information does not include any personally identifiable information and is used to inform the public about our platform's usage.

### 2.5 Anonymized Troubleshooting

- **Community Support**: Occasionally, we may discuss particular user behaviors on platforms like Discord for troubleshooting purposes. These discussions are always conducted anonymously to protect your identity.

## 3. Data Storage and Security

### 3.1 Hosting Environment

Each instance runs on a server in the region you choose for it. PocketHost has regions in the United States, Mexico, Brazil, Chile, the United Kingdom, the Netherlands, Germany, France, Spain, Sweden, South Africa, India, Japan, South Korea, Singapore and Australia; the current list is on the [Regions page](/docs/regions). The San Francisco region is hosted by **DigitalOcean**. The other regions are hosted by **Vultr**. Web traffic to PocketHost and your instances passes through **Cloudflare**, which provides TLS, CDN caching, and DDoS protection. Requests to your instance may pass through another PocketHost region on the way, over an encrypted connection.

Your account data, and your instances' settings and environment variables, are stored on PocketHost's control server, hosted by **Vultr** in New Jersey, USA.

#### Security Measures

- **Network Security**: Server firewalls allow only the ports the service needs, and traffic between our servers travels over encrypted tunnels.

- **Access Controls**: Administrative access to servers is by SSH key only. It is limited to PocketHost's operator and automated tools, including AI assistants, working under his control.

- **Backups**: PocketHost keeps some copies of your instance data (see "Backups" in section 3.2). We still recommend that you keep your own backups (see section 3.5).

### 3.2 PocketBase Instances

On PocketHost's newer servers, each instance runs in a sandbox that separates it from the server and from other instances. In the San Francisco region, each instance runs in its own Docker container.

#### Data at Rest

- **Encryption at Rest**: In every region except San Francisco, PocketHost stores your instance's data, including SQLite databases, uploaded files and logs, on encrypted drives. See [Encryption at Rest](/docs/encryption-at-rest). Data in the San Francisco region is stored on a DigitalOcean volume, which DigitalOcean states it encrypts at rest. The instance settings and environment variables on our control server are not encrypted at rest by PocketHost. You can encrypt fields inside your app, and you can have PocketBase encrypt your instance's settings with a key you set.

- **Potential Risks**: Encrypted drives are unlocked while a server runs, so a breach of administrative access to a server could expose the data in your PocketBase instance.

#### Backups

- **Point-in-Time History**: On PocketHost's newer servers, each instance has 72 hours of point-in-time history. It is kept on the same server as the instance.

- **Other Copies**: PocketHost may keep backup, snapshot or archived copies of an instance with one of its [sub-processors](/sub-processors), stored in the same country as the instance's region. They are deleted when no longer needed; backup retention is in section 5.2 of our [Terms of Service](/terms).

- **Control Server**: Our control server is backed up nightly to IDrive e2 in Oregon, USA.

### 3.3 SSH Security and Data Encryption

- **SSH Access**: Our servers accept SSH keys only, not passwords, so only the operator and tools under his control can access them.

- **In-Flight Data Encryption**: All data transmitted between our servers is encrypted using industry-standard protocols, safeguarding against interception.

### 3.4 Use of Cloudflare

We utilize **Cloudflare** services to enhance security and performance.

- **Caching**: Cloudflare provides intelligent caching to improve load times.

- **Origin Security**: Acts as a reverse proxy, offering DDoS mitigation, Web Application Firewall (WAF) protection, and SSL/TLS encryption.

- **SSL/TLS Encryption**: All connections between end-users and Cloudflare are encrypted, ensuring secure data transmission.

- **Inspection**: Cloudflare decrypts requests to apply its network protection, then sends them on to PocketHost over an encrypted connection.

### 3.5 Recommendations for Enhanced Security

- **Use of S3-Compatible Storage**: We strongly encourage users to configure PocketBase to use an S3-compatible storage service (like Amazon S3, Backblaze B2, or Wasabi) for file storage and backups, which offer encrypted at-rest storage.

- **Encrypted Backups**: S3 storage for backups keeps your data encrypted in transit, and at rest when your storage provider encrypts stored data.

## 4. Cookies and Tracking Technologies

- **Authentication and Analytics**: We use cookies to manage user authentication and gather analytics to improve our services. Analytics run through Google Analytics, and only after you accept cookies.

- **No Ad Tracking**: We do not use cookies or scripts for ad tracking or any similar purposes.

- **Opt-Out**: You can configure your browser settings to refuse cookies, but this may affect the functionality of our services.

## 5. Data Sharing and Disclosure

- **No Selling of Personal Data**: We do not sell or rent your personal information to anyone.

- **Third-Party Service Providers**: We may share your information with third-party service providers who assist us in operating our services, under written agreements that require them to protect it.

- **Legal Requirements**: We may disclose your information if required to do so by law or in response to valid requests by public authorities.

- **Who Processes Account Data**: These companies handle account data for us:
  - **Vultr**: our control server, in New Jersey, USA.
  - **IDrive e2**: backups and file storage for our control server, in Oregon, USA.
  - **Amazon Web Services**: sends PocketHost's emails, such as account confirmations, password resets and notices.
  - **Cloudflare**: carries web traffic to PocketHost.
  - **Google Workspace**: our support email.
  - **Google Analytics**: site analytics, only after you accept cookies.
  - **Anthropic**: AI assistance we use to handle support and operations. It may see your account records and support messages.
  - **GitHub**: private notes on support cases.
  - **Link (Stripe) and Lemon Squeezy**: sell PocketHost plans as merchants of record, under their own privacy policies (see section 2.3).

- **Where Account Data Is Stored**: PocketHost is based in the United States, and you give your account data directly to us there. It is stored in the United States. Cloudflare and Google may also handle it in their other data centre locations. The European Commission has not found that the United States gives the same level of protection as EU law, and PocketHost is not certified under the EU-US Data Privacy Framework. We protect account data with the measures in section 3 and the written agreements described above.

- **How Long We Keep It**: We keep account data for as long as your account is open. When you ask us to delete your account, we delete it from our live systems within 30 days. Copies in our control server's nightly backups are kept for 10 nights, then deleted. We keep support messages and case notes for as long as we need them to help you and to handle disputes. We may keep data longer where the law requires it.

## 6. User Rights

- **Access and Correction**: You have the right to access and correct your personal data at any time.

- **Data Portability**: You can request a copy of your data in a structured, machine-readable format.

- **Deletion**: You may request the deletion of your personal data, subject to certain legal obligations.

- **If You Are in the EU, UK or Switzerland**: Data protection law, such as the GDPR, gives you these rights for your account data. You can also ask us to restrict how we use it, object to how we use it, and withdraw your cookie consent at any time. You can complain to your data protection authority.

- **How to Ask**: Email ben@pockethost.io to use any of these rights.

- **Data in Someone Else's App**: If your data is stored in an app that a PocketHost customer runs, contact that app's owner. They decide how it is used.

## 7. Changes to This Privacy Policy

We may update our Privacy Policy periodically. We will notify you of any significant changes by posting the new Privacy Policy on this page with an updated effective date.

## 8. Contact Us

If you have any questions or concerns about this Privacy Policy, please contact us at:

- **Email**: ben@pockethost.io
- **Company**: Allfree Group LLC, doing business as PocketHost
- **Address**: 255 North Sierra, Reno, NV 89501.

PocketHost has not appointed a data protection officer, or a representative in the EU or the UK.

</div>
