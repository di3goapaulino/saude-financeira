"use strict";
const app = document.getElementById("app");
let me = null, page = "dashboard", temporary = false, providers = [];
const brl = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

// el cria elementos; textos do usuário nunca são interpretados como HTML.
function el(tag, props = {}, ...children) {
  const e = Object.assign(document.createElement(tag), props);
  e.append(...children.filter(c => c !== null && c !== false));
  return e;
}

async function api(method, path, body) {
  const r = await fetch("/api/" + path, {
    method, headers: { "Content-Type": "application/json" },
    body: body && JSON.stringify(body),
  });
  const data = r.status === 204 ? null : await r.json().catch(() => ({}));
  if (!r.ok) {
    if (r.status === 401 && me) { me = null; showAuth(); }
    throw new Error(data?.message || "Falha na requisição");
  }
  return data;
}

const demoNotice = () => temporary && el("div", { className: "card bad", role: "note" },
  "Versão de demonstração: cadastros e dados são apagados quando o servidor reinicia. Não use informações reais.");

function onSubmit(form, errorBox, action) {
  form.onsubmit = async ev => {
    ev.preventDefault();
    errorBox.textContent = "";
    const button = form.querySelector(".primary");
    button.disabled = true;
    try { await action(); } catch (e) { errorBox.textContent = e.message; }
    button.disabled = false;
  };
}

function showAuth(register = false) {
  const name = el("input", { name: "name", required: true, autocomplete: "name" });
  const email = el("input", { name: "email", type: "email", required: true, autocomplete: "email" });
  const password = el("input", { name: "password", type: "password", required: true, minLength: register ? 8 : 1,
    autocomplete: register ? "new-password" : "current-password" });
  const error = el("div", { className: "bad", role: "alert" },
    { social: "Não foi possível entrar pela rede social. Tente novamente.",
      email: "Já existe uma conta com esse e-mail. Entre da forma que usou no cadastro." }[
      new URLSearchParams(location.search).get("erro")] || "");
  history.replaceState(null, "", "/");
  const social = providers.map(p => el("a", { className: "button", href: "/api/auth/" + p.id + "/start" }, "Continuar com " + p.name));
  const form = el("form", {},
    register && el("label", {}, "Nome", name),
    el("label", {}, "E-mail", email),
    el("label", {}, "Senha", password),
    error,
    el("button", { className: "primary" }, register ? "Criar conta" : "Entrar"),
    el("button", { type: "button", onclick: () => showAuth(!register) }, register ? "Já tenho conta" : "Quero me cadastrar"));
  onSubmit(form, error, async () => {
    await api("POST", "auth/" + (register ? "register" : "login"), { name: name.value, email: email.value, password: password.value });
    await start();
  });
  app.replaceChildren(el("main", { className: "auth card" }, el("h1", {}, "Saúde Financeira"),
    el("p", { className: "mute" }, register ? "Crie sua conta para começar." : "Entre para ver seu painel."),
    demoNotice(), form,
    ...(social.length ? [el("p", { className: "mute" }, "ou"), el("div", { className: "social" }, ...social)] : [])));
}

async function show(next) {
  page = next;
  const main = el("main", {}, ...[demoNotice()].filter(Boolean));
  const tab = (id, title) => el("button", { className: page === id ? "on" : "", onclick: () => show(id) }, title);
  app.replaceChildren(
    el("header", {}, el("h1", {}, "Olá, " + me.name),
      el("button", { onclick: async () => { await api("POST", "auth/logout", {}); me = null; showAuth(); } }, "Sair")),
    el("nav", {}, tab("dashboard", "Início"), ...me.resources.map(r => tab(r.name, r.title))),
    main);
  try {
    if (page === "dashboard") await dashboard(main);
    else await list(main, me.resources.find(r => r.name === page));
  } catch (e) { main.append(el("p", { className: "bad" }, e.message)); }
}

const stat = (title, value, note, cls = "card") => el("div", { className: cls },
  el("div", { className: "mute" }, title), el("div", { className: "big" }, brl.format(value)),
  note ? el("div", { className: "mute" }, note) : null);

const bar = (label, value, max, text) => el("div", {},
  el("div", { className: "row" }, el("span", {}, label), el("span", {}, text)),
  el("progress", { value: Math.min(value, max), max: max || 1, ariaLabel: label }));

async function dashboard(main) {
  const d = await api("GET", "dashboard");
  const empty = !d.currentBalance && !d.monthIncome && !d.monthExpense && !d.totalDebt && !d.monthlySubscriptions;
  main.append(...[
    empty && el("div", { className: "card" }, "Comece cadastrando uma conta e seu primeiro lançamento."),
    ...d.alerts.map(a => el("div", { className: "card bad", role: "alert" }, "⚠ " + a)),
    stat("Disponível por dia até o fim do mês", d.dailyAvailableAmount,
      "Saldo menos " + brl.format(d.pendingCommitments) + " ainda a pagar neste mês", "card hero"),
    el("h2", {}, "A pagar"),
    ...(d.pending.length ? d.pending.map(pendingCard)
      : [el("div", { className: "card mute" }, "Nada pendente neste mês.")]),
    el("div", { className: "grid" },
      stat("Saldo em contas", d.currentBalance),
      stat("Receitas do mês", d.monthIncome),
      stat("Despesas do mês", d.monthExpense),
      stat("Dívida total", d.totalDebt, "Cartões: " + brl.format(d.creditCardDebt)),
      stat("Parcelas de empréstimos", d.loanInstallments, "por mês"),
      stat("Assinaturas", d.monthlySubscriptions, "por mês")),
    el("h2", {}, "Orçamento do mês"),
    el("div", { className: "card" }, d.budget
      ? bar("Despesas", d.monthExpense, d.budget.plannedExpense, brl.format(d.monthExpense) + " de " + brl.format(d.budget.plannedExpense))
      : el("button", { onclick: () => show("budgets") }, "Definir orçamento")),
    el("h2", {}, "Despesas por categoria"),
    el("div", { className: "card" }, ...(d.expensesByCategory.length
      ? d.expensesByCategory.map(c => bar(c.name, c.amount, d.monthExpense, brl.format(c.amount)))
      : [el("span", { className: "mute" }, "Nenhuma despesa neste mês.")])),
  ].filter(Boolean));
}

const kinds = { subscriptions: "Assinatura", loans: "Parcela de empréstimo", cards: "Fatura do cartão" };

function pendingCard(p) {
  const card = el("div", { className: "card" });
  const summary = () => card.replaceChildren(el("div", { className: "row" },
    el("div", {}, p.name, el("div", { className: "mute" }, kinds[p.kind] + " · " + brl.format(p.amount))),
    el("button", { onclick: open }, "Pagar")));
  const open = async () => {
    let accounts, categories;
    try { [accounts, categories] = await Promise.all([api("GET", "accounts"), api("GET", "categories")]); }
    catch (e) { return alert(e.message); }
    const amount = el("input", { type: "number", step: "0.01", min: "0.01", required: true, name: "amount", value: p.amount.toFixed(2) });
    const account = input({ name: "accountId", type: "account" }, undefined, categories, accounts, false);
    account.options[0].textContent = "Nenhuma (já está descontado do saldo)";
    const other = categories.find(c => c.name === "Outros");
    const category = input({ name: "categoryId", type: "category" }, other?.id, categories);
    const error = el("div", { className: "bad", role: "alert" });
    const form = el("form", {},
      el("strong", {}, "Pagar " + p.name),
      el("label", {}, "Valor pago", amount),
      el("label", {}, "Pagar com a conta", account),
      el("label", {}, "Categoria", category),
      error,
      el("button", { className: "primary" }, "Confirmar pagamento"),
      el("button", { type: "button", onclick: summary }, "Cancelar"));
    onSubmit(form, error, async () => {
      await api("POST", p.kind + "/" + p.id + "/pay",
        { amount: Number(amount.value), accountId: account.value, categoryId: category.value });
      await show("dashboard");
    });
    card.replaceChildren(form);
  };
  summary();
  return card;
}

function today() {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "America/Sao_Paulo" }).format(new Date());
}

function input(field, value, categories, accounts, editing) {
  const props = { name: field.name, required: true };
  if (field.type === "account") {
    const s = el("select", { name: field.name },
      el("option", { value: "" }, "Nenhuma (não altera o saldo)"),
      ...accounts.map(a => el("option", { value: a.id }, a.name + " · " + a.bank)));
    s.value = editing ? value ?? "" : accounts[0]?.id ?? "";
    return s;
  }
  if (field.type === "select" || field.type === "category") {
    const options = field.type === "select" ? field.options : categories.map(c => ({ value: c.id, label: c.name }));
    const s = el("select", props, ...options.map(o => el("option", { value: o.value }, o.label)));
    if (value !== undefined) s.value = value;
    return s;
  }
  if (field.type === "bool") return el("input", { name: field.name, type: "checkbox", checked: value ?? field.default ?? false });
  const i = el("input", props);
  if (field.type === "money") Object.assign(i, { type: "number", step: "0.01" }, field.negative ? {} : { min: "0" });
  else if (field.type === "int") Object.assign(i, { type: "number", step: "1", min: String(field.min || 0), max: String(field.max) });
  else if (field.type === "date") Object.assign(i, { type: "date" });
  else i.maxLength = 120;
  const [year, month] = today().split("-").map(Number);
  const fallback = { date: today(), month, year }[field.name];
  i.value = value ?? fallback ?? "";
  return i;
}

function describe(field, value, categories, accounts) {
  if (field.type === "account") return accounts.find(a => a.id === value)?.name ?? "Nenhuma";
  if (field.type === "money") return brl.format(value);
  if (field.type === "bool") return value ? "Sim" : "Não";
  if (field.type === "select") return field.options.find(o => o.value === value)?.label ?? value;
  if (field.type === "category") return categories.find(c => c.id === value)?.name ?? "—";
  if (field.type === "date") return value.split("-").reverse().join("/");
  return String(value);
}

async function list(main, res) {
  const [items, categories, accounts] = await Promise.all([res.name, "categories", "accounts"].map(n => api("GET", n)));
  if (res.name === "transactions") items.sort((a, b) => b.date.localeCompare(a.date));
  const box = el("div");
  const edit = item => {
    const error = el("div", { className: "bad", role: "alert" });
    const inputs = res.fields.map(f => [f, input(f, item?.[f.name], categories, accounts, Boolean(item))]);
    const form = el("form", { className: "card" },
      el("h2", {}, item ? "Editar" : "Novo cadastro"),
      ...inputs.map(([f, i]) => f.type === "bool" ? el("label", { className: "check" }, i, f.label) : el("label", {}, f.label, i)),
      error,
      el("button", { className: "primary" }, "Salvar"),
      el("button", { type: "button", onclick: () => box.replaceChildren() }, "Cancelar"));
    onSubmit(form, error, async () => {
      const body = Object.fromEntries(inputs.map(([f, i]) => [f.name,
        f.type === "bool" ? i.checked : f.type === "money" || f.type === "int" ? Number(i.value) : i.value]));
      await api(item ? "PUT" : "POST", res.name + (item ? "/" + item.id : ""), body);
      await show(res.name);
    });
    box.replaceChildren(form);
    form.querySelector("input,select").focus();
  };
  const remove = async item => {
    if (!confirm("Excluir este registro?")) return;
    try { await api("DELETE", res.name + "/" + item.id); await show(res.name); }
    catch (e) { alert(e.message); }
  };
  main.append(
    el("div", { className: "row" }, el("h2", {}, res.title), el("button", { className: "primary", onclick: () => edit() }, "Adicionar")),
    box,
    ...(items.length ? items.map(item => el("div", { className: "card row" },
      el("div", {}, ...res.fields.map((f, n) => el("div", { className: n ? "mute" : "" },
        n ? f.label + ": " + describe(f, item[f.name], categories, accounts) : describe(f, item[f.name], categories, accounts)))),
      el("div", {}, !item.paidKind && el("button", { onclick: () => edit(item) }, "Editar"), " ",
        el("button", { className: "bad", onclick: () => remove(item) }, "Excluir"))))
      : [el("p", { className: "mute" }, "Nada cadastrado ainda.")]));
}

async function start() {
  try { ({ temporary, providers } = await api("GET", "info")); } catch { /* segue sem o aviso */ }
  try { me = await api("GET", "me"); } catch { return showAuth(); }
  await show("dashboard");
}
start();
