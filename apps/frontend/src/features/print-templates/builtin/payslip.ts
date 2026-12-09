/**
 * แม่แบบมาตรฐาน "สลิป" — ใบแจ้งค่าแรงผู้รับเหมา / สลิปเงินเดือน: 1 คนต่อหน้า (.sheet)
 * หัวกระดาษบริษัท + ชื่อเอกสาร / งวด, ข้อมูลผู้รับเงิน, รายได้ | รายการหัก สองคอลัมน์, ยอดสุทธิ + ตัวอักษร, ช่องลงนาม
 * ใช้ข้อมูลรูปแบบ SlipPrintData
 */
export const PAYSLIP_TEMPLATE = `<style>
  .slip h1, .slip h2, .slip p { margin: 0; }
  .slip .head { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; padding-bottom: 12px; border-bottom: 2px solid #262626; }
  .slip .legal { font-size: 16px; font-weight: 700; }
  .slip .muted { color: #525252; }
  .slip .title { text-align: right; flex-shrink: 0; }
  .slip .title h1 { font-size: 19px; font-weight: 700; }
  .slip .facts { display: grid; grid-template-columns: auto 1fr; column-gap: 12px; row-gap: 2px; margin-top: 4px; }
  .slip .facts dt { color: #525252; }
  .slip .facts dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .slip .who { display: grid; grid-template-columns: 1fr 1fr; gap: 4px 24px; margin-top: 12px; padding: 10px 12px; border: 1px solid #a3a3a3; border-radius: 4px; }
  .slip .who .name { grid-column: 1 / -1; font-weight: 600; font-size: 15px; }
  .slip .who span { color: #525252; }
  .slip .cols { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; margin-top: 16px; }
  .slip h2 { font-size: 14px; font-weight: 600; padding-bottom: 4px; border-bottom: 1px solid #a3a3a3; }
  .slip dl.rows { display: grid; grid-template-columns: 1fr auto; margin: 6px 0 0; row-gap: 4px; }
  .slip dl.rows dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .slip .sub { display: flex; justify-content: space-between; margin-top: 8px; padding-top: 6px; border-top: 1px solid #d4d4d4; font-weight: 600; }
  .slip .sub span:last-child { font-variant-numeric: tabular-nums; }
  .slip .net { display: grid; grid-template-columns: 1fr auto; align-items: center; gap: 12px; margin-top: 16px; padding: 10px 12px; background: #f5f5f5; border-radius: 4px; }
  .slip .net .words { text-align: center; font-weight: 600; }
  .slip .net .amount { font-size: 17px; font-weight: 700; font-variant-numeric: tabular-nums; }
  .slip .note { margin-top: 8px; font-size: 12px; color: #404040; white-space: pre-line; }
  .slip .signs { margin-top: auto; padding-top: 48px; display: grid; grid-template-columns: 1fr 1fr; gap: 32px; break-inside: avoid; }
  .slip .sign { text-align: center; }
  .slip .sign .line { margin: 0 auto; height: 36px; width: 14rem; max-width: 100%; border-bottom: 1px dotted #525252; }
  .slip .sign .date { font-size: 12px; color: #525252; }
</style>
{{#each slips}}
<div class="sheet slip">
  <div class="head">
    <div>
      <p class="legal">{{../company.legal_name_th}}</p>
      <p>{{../company.address}}</p>
      {{#if ../company.tax_id}}<p class="muted">{{../labels.tax_id}} {{../company.tax_id}}</p>{{/if}}
    </div>
    <div class="title">
      <h1>{{../title}}</h1>
      <dl class="facts">
        <dt>{{../labels.period}}</dt><dd>{{../period}}</dd>
        <dt>{{../labels.document_no}}</dt><dd>{{../document_no}}</dd>
      </dl>
    </div>
  </div>

  <div class="who">
    <p class="name">{{name}}</p>
    {{#each info}}<p><span>{{label}}</span> {{value}}</p>{{/each}}
  </div>

  <div class="cols">
    <section>
      <h2>{{../labels.earnings}}</h2>
      <dl class="rows">{{#each earnings}}<dt>{{label}}</dt><dd>{{value}}</dd>{{/each}}</dl>
      <p class="sub"><span>{{../labels.total_earnings}}</span><span>{{total_earnings}}</span></p>
    </section>
    <section>
      <h2>{{../labels.deductions}}</h2>
      <dl class="rows">{{#each deductions}}<dt>{{label}}</dt><dd>{{value}}</dd>{{/each}}</dl>
      <p class="sub"><span>{{../labels.total_deductions}}</span><span>{{total_deductions}}</span></p>
    </section>
  </div>

  <div class="net">
    <p class="words">{{#if net_in_words}}({{net_in_words}}){{/if}}</p>
    <p class="amount">{{../labels.net}} {{net}}</p>
  </div>
  {{#if note}}<p class="note">{{note}}</p>{{/if}}

  <div class="signs">
    <div class="sign"><div class="line"></div><p style="margin-top:4px">{{../labels.receiver}}</p><p class="date">{{../labels.sign_date}}</p></div>
    <div class="sign"><div class="line"></div><p style="margin-top:4px">{{../labels.payer}}</p><p class="date">{{../labels.sign_date}}</p></div>
  </div>
</div>
{{/each}}`
