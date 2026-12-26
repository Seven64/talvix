# TALVIX on a smartphone

[Deutsch](../SMARTPHONE.md) · **English**

Kept short, made to be read on the phone. Everything else is in the [user manual](USER-MANUAL.md).

**Jump to:**

- [Set up](#set-up)
- [Find your way around](#find-your-way-around)
- [Receive goods](#receive-goods)
- [Issue goods](#issue-goods)
- [Without a purchase or sales order](#without-a-purchase-or-sales-order)
- [How to scan](#how-to-scan)
- [Correct mistakes](#correct-mistakes)
- [Look up a product](#look-up-a-product)
- [Create a new product](#create-a-new-product)
- [Print a label](#print-a-label)
- [Store a barcode](#store-a-barcode)
- [Check stock](#check-stock)
- [If something does not work](#if-something-does-not-work)

## Set up

Once per phone.

1. Open the address you received from your administration in the browser. Ideally it starts with `https://`.
   If the page is called “Connect this device to TALVIX”, follow the steps there. This is only needed once.
2. Enter client, user and password, then **Log on**.
3. Save it as a bookmark, or add it to the home screen from the browser menu.
4. The first time you scan, the browser asks for the camera: **Allow**.

There is no app in the store. The page adapts to the phone by itself.

> **Without `https://`** the camera stays off. A photo of the code, a hand-held scanner and typing still work.

## Find your way around

**At the top, from left to right:**

- **Sidebar:** list of all transactions
- **Magnifying glass:** search, for example “scan”
- **Three dots:** menu with everything, including “Log off”

**Below that:**

- **Arrow:** back one page
- **Field:** type a code, for example `ZSCAN`
- **Question mark:** help on the field you tapped

**At the bottom:** the buttons of the page, such as **Post**. Below them the latest message; tap it to read all of it.

**Good to know:**

- One tap opens a row.
- You can rotate the phone at any time, entries are kept.
- **Scan goods** is under “Favorites” on the start page. If you have changed your favorites before, add `ZSCAN` in the list with
  the star.

## Receive goods

For a purchase order. The picture shows the German interface.

![Scanning: camera image, message, quantity per scan and post](../images/scannen-kamera.png)

1. Open **Scan goods** (`ZSCAN`).
2. Tap **Goods receipt for purchase order**.
3. Choose the purchase order: tap it in the list, type the number, or read it from the delivery note with the barcode symbol.
4. Tap **Scan**.
5. Hold one item after the other inside the frame.
6. All counted? **Post**.

After every scan the message says what has been counted: “Screw: 3 of 5 ST counted”.

**Nothing is saved until you post.** TALVIX then shows the document number.

Want to enter the delivery note number or a note? Tap **Close** before posting, then all fields are visible.

## Issue goods

For a sales order.

1. Open **Scan goods** (`ZSCAN`).
2. Tap **Goods issue for sales order**.
3. Choose the order.
4. **Scan**, hold the items inside the frame one after the other.
5. **Post**.

You cannot count more than was ordered. You cannot post more than is in stock.

## Without a purchase or sales order

For samples, found goods, breakage or own consumption. This needs a separate permission, usually held by warehouse management.

1. Open **Scan goods**.
2. Tap **Goods receipt without purchase order** or **Goods issue without order**.
3. **Scan**, then **Close**.
4. Enter a **reason**. It is mandatory.
5. For a receipt, check the price. If empty, TALVIX uses the average so far.
6. **Post**.

## How to scan

- **A code counts once** as long as it is in the picture.
- **Another piece of the same item:** take it away briefly, about a second, and hold it up again.
- **High tone, short vibration:** counted. **Low tone, double vibration:** rejected, read the message. The iPhone does not vibrate.
- **Whole boxes:** change “Quantity per scan”, for example to 12. The value stays. Set it back to 1 afterwards.
- **Too dark?** Use the **Light** button, if the phone offers it.
- **Finished or taking a break:** **Close**. The camera switches off by itself when you change to another app. What you counted is kept.

**If a code cannot be read:**

- move closer or a little further away
- hold the code straight and completely inside the frame
- avoid reflections, smooth out the foil
- otherwise type the number into “Barcode or material number” and tap **Count**

**With a hand-held scanner (Bluetooth):** just scan, you do not have to tap the field. The scanner has to send `Enter` afterwards.

The images stay on the phone. TALVIX neither stores nor sends them.

## Correct mistakes

**Before posting:** **Close**, then change the quantity on the card of the item. 0 means: do not post.

**After posting:**

1. Open the document. Right after posting it is already open. Later use `MIGO` (receipt) or `VL01N` (issue), or without an order
   `MB1C` or `MB1A` and **Documents**.
2. **Reverse**, check the date, **Post reversal**.
3. Scan and post again.

Nothing is ever deleted; the reversal is a document of its own.

## Look up a product

1. Open **Scan goods** (`ZSCAN`).
2. Tap **Scan** and hold the product inside the frame.

TALVIX shows description, price and stock. Labels you printed yourself work the same way.

## Create a new product

This requires the permission for `MM01`.

1. In **Scan goods**, scan the code of the new product.
2. TALVIX does not know it and opens **Create material**. The barcode is already filled in.
3. Enter a **description**, check unit and price.
4. **Save**.

With **goods receipt without purchase order** this works in the middle of counting. You then go on counting, and the new product is already included.

**A product without a barcode?** Tap **Create material**, leave the barcode empty, save and print a label.

## Print a label

1. Look up the product and tap **Print label**.
2. Choose the size of the labels in the printer and enter the count.
3. **Create labels**, then tap the file.
4. Open the file and send it to the printer through “Share” or “Print”, at 100 %.

Is the label printer connected to a computer? Print there with one click: `ZLABEL`.

## Store a barcode

For a product that already exists. This requires the permission for `MM02`.

1. Open `MM02`, search for the material and tap it.
2. Tap the barcode symbol next to **Barcode** and read the code.
3. **Save**.

Many at once: the column “Barcode” in the [data import](IMPORT.md), preferably at a computer.

## Check stock

1. Open `MMBE`.
2. Tap the barcode symbol and scan the item.

“On hand” is what is in the warehouse. “Available” subtracts what has already been promised.

## If something does not work

**“The camera only works over HTTPS”**
Tap **Take photo** or type the code. Your administration can fix it permanently:
[set up the camera](INSTALLATION.md#camera-for-the-barcode-scanner).

**“The browser has no access to the camera”**
Allow the camera for this page in the browser settings, then reload.
Post first: reloading discards what you have counted.

**“The camera cannot be used”**
Close other apps that use the camera and try again.

**“Barcode recognition could not start”**
Check the connection. The first scan loads about 1 MB.

**“There is no material for …”**
The product is new, its barcode is missing, or you lack the permission to create it.
[Create it](#create-a-new-product), [store the barcode](#store-a-barcode) or ask.

**“Material … is not open in …”**
The item does not belong to this order or has already been fully delivered.

**“only … are open”**
Check “Quantity per scan”. If more really arrived, purchasing has to change the purchase order first.

**“insufficient stock”**
Post less, or record the receipt first.

**“… has been changed in the meantime”**
Someone changed the order. Go back, reopen it and count again.

**An activity is missing in “Scan goods”**
You lack the permission for it. Ask your administration.

**Connection lost**
If it returns within two minutes, you continue where you were. Otherwise reopen and count again. Not sure whether it was posted?
Check `MB51` before you post again.

## What is not possible yet

- Scanning without a connection
- Storage locations, batches, serial numbers and stocktaking
- Several barcodes for one material
- “Final delivery” while scanning; use `MIGO` or `VL01N` for that
