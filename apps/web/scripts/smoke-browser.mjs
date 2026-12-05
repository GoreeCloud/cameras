// Run against an isolated locally launched service, with the local fixture token supplied by environment.
import {chromium} from '@playwright/test';
import assert from 'node:assert/strict';
const url=process.env.CAMERAS_SMOKE_URL;
const token=process.env.CAMERAS_TOKEN;
assert.match(url??'',/^http:\/\/127\.0\.0\.1:\d+$/);assert.ok(token?.length>=32);
const browser=await chromium.launch({headless:true});
try{
 const page=await browser.newPage({viewport:{width:1440,height:900}});
 const failures=[];page.on('pageerror',e=>failures.push(e.message));
 await page.goto(url);
 await page.getByLabel('Local access token').fill('x'.repeat(32));
 await page.getByRole('button',{name:'Connect',exact:true}).click();
 await page.getByRole('alert').filter({hasText:'Access denied'}).waitFor();
 await page.getByLabel('Local access token').fill(token);
 await page.getByRole('button',{name:'Connect',exact:true}).click();
 await page.getByRole('heading',{name:'Playback'}).waitFor();
 await page.getByRole('button',{name:/Synthetic test camera/}).first().click();
 await page.locator('video').waitFor();
 await page.waitForFunction(()=>document.querySelector('video')?.readyState>=2);
 assert.ok(await page.locator('video').evaluate(v=>v.duration>=3.9&&v.duration<=4.1));
 assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0);
 await page.getByRole('button',{name:'Toggle appearance'}).click();
 assert.equal(await page.locator('.gc-app').getAttribute('data-gc-theme'),'dark');
 await page.setViewportSize({width:390,height:844});
 assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
 await page.getByRole('button',{name:'Sign out'}).click();
 await page.getByLabel('Local access token').waitFor();
 assert.equal(await page.locator('video').count(),0);assert.deepEqual(failures,[]);
 console.log('BROWSER PASS: denial, login, authorized clip decode, memory-only token, theme, mobile width, sign-out');
}finally{await browser.close()}
