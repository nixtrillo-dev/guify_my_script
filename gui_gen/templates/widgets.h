// Custom widget classes
class AppComboBox : public QComboBox {
public:
    using QComboBox::QComboBox;

protected:
    void showPopup() override;
    void hidePopup() override;
    void paintEvent(QPaintEvent *event) override;

private:
    bool m_popupOpen = false;
};

class AppDialog : public QDialog {
public:
    explicit AppDialog(QWidget *parent = nullptr);
    ~AppDialog() override;

    QVBoxLayout *contentLayout() const;

protected:
    bool event(QEvent *event) override;
    bool eventFilter(QObject *watched, QEvent *event) override;

private:
    Qt::Edges resizeEdges(const QPoint &pos) const;
    void setCursorForEdges(Qt::Edges edges);
    void toggleMaximized();

    QLabel *m_titleLabel = nullptr;
    QVBoxLayout *m_contentLayout = nullptr;
    QPushButton *m_maxButton = nullptr;
};

class InternalListWidget : public QListWidget {
protected:
    void mouseReleaseEvent(QMouseEvent *event) override;
public:
    InternalListWidget(QWidget *parent = nullptr) : QListWidget(parent) {}
};

class CheckableListWidget : public QWidget {
public:
    QLineEdit *searchBox;
    QWidget *headerWidget;
    QLabel *statusLabel;
    QPushButton *toggleAllBtn;
    InternalListWidget *listWidget;
    QListWidgetItem *separatorItem;

    int minChecked = 0;
    int maxChecked = 0; // 0 implies no limit
    bool isUpdating = false;
    bool radioMode = false;

    CheckableListWidget(QWidget *parent = nullptr);
    void updateHeader();
    void addItem(const QString &text, bool checked = false);
    void addItem(const QString &text, const QString &userData, bool checked = false);
    void clear();
    QStringList checkedItems() const;
    QStringList checkedItemIndexes() const;
    void setCheckedItems(const QStringList &items);
    bool isValid() const;
};

class TableHorizontalScrollBar : public QScrollBar {
public:
    explicit TableHorizontalScrollBar(QWidget *parent = nullptr) : QScrollBar(Qt::Horizontal, parent) {}
protected:
    void mousePressEvent(QMouseEvent *event) override;
    void mouseMoveEvent(QMouseEvent *event) override;
    void mouseReleaseEvent(QMouseEvent *event) override;
private:
    bool m_draggingThumb = false;
    int m_dragOffset = 0;
    QRect thumbRect() const;
    void updateThumbFromMouse(int x);
};

class TableFieldWidget : public QWidget {
public:
    explicit TableFieldWidget(const QJsonArray &schema, bool allowInsert, bool allowUpdate,
                              bool allowDelete, int maxHeight = 500, QWidget *parent = nullptr);
    bool loadRows(const QJsonValue &payload, bool endpointRows, QStringList *errors = nullptr);
    QJsonArray rows(QStringList *errors = nullptr) const;
    bool hasRows() const;
    bool hasActiveFiltersOrSorting() const;
    void clearFiltersAndSorting();
    void moveFocusOut(bool forward);
    QTableWidget *table = nullptr;
    QTableWidget *actionsTable = nullptr;
protected:
    void resizeEvent(QResizeEvent *event) override;
    bool eventFilter(QObject *watched, QEvent *event) override;
private:
    QJsonArray m_schema;
    QVector<QStringList> m_filterValues;
    QVector<bool> m_filterActive;
    bool m_allowInsert = true;
    bool m_allowUpdate = true;
    bool m_allowDelete = true;
    bool m_autoFitColumns = true;
    bool m_confirmDelete = true;
    bool m_inAutoFit = false;
    bool m_heightUpdatePending = false;
    int m_maxHeight = 500;
    QVector<bool> m_wordWrapColumns;
    int m_nextRowId = 1;
    int m_sortColumn = -1;
    Qt::SortOrder m_sortOrder = Qt::AscendingOrder;
    void addRow(const QJsonArray &values, bool endpointRow);
    void applyFilters();
    void showErrors(const QStringList &errors);
    void openColumnMenu(int column, const QPoint &globalPosition);
    void sortByColumn(int column, Qt::SortOrder order);
    void clearSorting();
    void autoFitColumns(bool force = false);
    void syncActionTable();
    void syncActionSelection();
    void updateTableWidth();
    void adjustHeightToContents();
    void scheduleHeightAdjustment();
    void updateHeaderIndicators();
    void appendNewRow();
    void promoteNewRow(int row);
    void retallyRows();
    void deleteRowById(int id);
    void editRowById(int id);
    int rowForId(int id) const;
};

class TableFilterHeader : public QHeaderView {
public:
    explicit TableFilterHeader(Qt::Orientation orientation, QWidget *parent = nullptr) : QHeaderView(orientation, parent) {}
    std::function<void(int, const QPoint &)> menuHandler;
    QVector<bool> filteredColumns;
    int sortedColumn = -1;
    Qt::SortOrder sortedOrder = Qt::AscendingOrder;
protected:
    void paintSection(QPainter *painter, const QRect &rect, int logicalIndex) const override;
    void mousePressEvent(QMouseEvent *event) override;
};

class TableRowHeader : public QHeaderView {
public:
    explicit TableRowHeader(Qt::Orientation orientation, QWidget *parent = nullptr) : QHeaderView(orientation, parent) {}
protected:
    void paintSection(QPainter *painter, const QRect &rect, int logicalIndex) const override;
};

class TableCellDelegate : public QStyledItemDelegate {
public:
    explicit TableCellDelegate(const QJsonObject &column, QObject *parent = nullptr);
    QWidget *createEditor(QWidget *parent, const QStyleOptionViewItem &option, const QModelIndex &index) const override;
    void setEditorData(QWidget *editor, const QModelIndex &index) const override;
    void setModelData(QWidget *editor, QAbstractItemModel *model, const QModelIndex &index) const override;
    void setWordWrap(bool enabled) { m_wordWrap = enabled; }
    QSize sizeHint(const QStyleOptionViewItem &option, const QModelIndex &index) const override;
    void paint(QPainter *painter, const QStyleOptionViewItem &option, const QModelIndex &index) const override;
    bool eventFilter(QObject *object, QEvent *event) override;
private:
    QJsonObject m_column;
    bool m_wordWrap = false;
};
